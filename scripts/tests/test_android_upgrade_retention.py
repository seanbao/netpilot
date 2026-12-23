import copy
import io
import tarfile
import tempfile
import hashlib
import json
import sqlite3
import subprocess
from pathlib import Path
import unittest
from unittest.mock import patch
from contextlib import redirect_stdout

from scripts.android_upgrade_retention import (
    RetentionError, configuration_projection, digest, read_projection, unpack_private_snapshot, verify_retention,
    main, verify_runtime_retention, capture,
)
from scripts.android_host_gc_witness import (
    WitnessError, row_digest as host_row_digest, projection as host_gc_projection,
    allowed_gc, validate_event, WINDOW_MS,
)


# Pure mock SQLite/files only: not Android, native actor or protobuf evidence.
PRIVATE_VALUE = "https://mock.invalid/private-subscription?token=never-export-this"


def create_snapshot(root):
    core = root / "no_backup" / "netpilot"
    blobs = core / "profile-content" / "blobs"
    blobs.mkdir(parents=True)
    content = ("rules: [MATCH,DIRECT]\n# " + PRIVATE_VALUE).encode()
    sha = hashlib.sha256(content).hexdigest()
    (blobs / (sha + ".blob")).write_bytes(content)
    reference = {"content_sha256": "sha256:" + sha, "content_size_bytes": len(content)}
    business = {
        "last_profile_id": "p", "profiles": {"p": {
            "profile": {"id": "p", "source_name": PRIVATE_VALUE}, "updated_at": 10,
            "content_ref": reference, "subscription": {"url": PRIVATE_VALUE, "last_update": 10},
            "history": [{"backup_ref": reference, "created_at": 9}],
            "repair_inputs": {"revision": 1, "items": [{"id": "draft", "selected_path": "original"}],
                              "scoped_items": [{"id": "scoped-draft", "recipe": {"first_member": "first-edge"}}]},
            "transfer_controls": {"revision": 1, "paused": ["original-target"]}}},
        "routing_policy": {"p": {"mode": "custom"}},
        "routing_policy_authority": {"version": 1, "migration_state": "adopted", "adoption_witness_sha256": "original"},
        "rule_overlays": {"p": [{"id": "overlay", "value": PRIVATE_VALUE}]},
        "app_vpn_scopes": {"p": {"mode": "include", "package_names": ["mock.private.app"]}},
        "enhancement_grants": {"schema_version": 1, "epoch": 3, "clock_unix_ms": 100,
            "migration": {"p": {"state": "pending_review", "reason": "legacy_intent_requires_explicit_scope_review"}},
            "slots": [{"profile_id": "p", "scope_sha256": "scope", "revision": 1, "state": "active",
                       "reason": "explicit_review_confirm", "changed_at_unix_ms": 100,
                       "record": {"id": "grant", "permissions": {"direct_to_proxy": False}, "origin": "explicit"}}]},
        "runtime_persistent_repairs": {"schema_version": 1, "epoch": 3, "clock_unix_ms": 100,
            "records": [
                {"record": {"id": "legacy", "reviewed": {"source": PRIVATE_VALUE}}, "revision": 1,
                 "state": "enabled", "changed_at_unix_ms": 100,
                 "recent_uses": [{"attempt_id": "use-legacy", "bytes": 5}],
                 "native_binding": {"owner_epoch": "old-owner"}},
                {"scoped": {"id": "scoped", "recipe": {"first_member": "first-edge"}, "source": {"profile_id": "p"}},
                 "revision": 2, "state": "enabled", "changed_at_unix_ms": 100,
                 "scoped_recent_uses": [{"attempt_reference": "use-scoped", "bytes": 6}]}]},
        "runtime_temporary_target_routes": {"schema_version": 1, "epoch": 1, "clock_unix_ms": 100,
            "records": [{"record": {"record_id": "temporary", "expires_at_unix_ms": 120,
                                   "scope": {"domain": "mock.invalid"}},
                         "source_observation": {"attempt_id": "original"}, "revision": 1,
                         "state": "active", "changed_at_unix_ms": 100}]}}
    with sqlite3.connect(core / "netpilot-runtime-history.sqlite3") as db:
        db.executescript("""
            CREATE TABLE core_business_state(singleton INTEGER, payload BLOB);
            CREATE TABLE core_state_meta(singleton INTEGER, state_schema INTEGER, lineage TEXT,
                database_id TEXT, storage_schema INTEGER, generation INTEGER,
                mutation_journal_generation INTEGER, mutation_dedupe_floor_unix_ms INTEGER);
            INSERT INTO core_state_meta VALUES(1, 13, 'core-lineage', 'core-database', 1, 3, 4, 0);
            CREATE TABLE runtime_history_meta(singleton INTEGER, database_id TEXT, storage_schema INTEGER, lineage TEXT, generation INTEGER);
            INSERT INTO runtime_history_meta VALUES(1, 'history-database', 1, 'history-lineage', 3);
            CREATE TABLE runtime_history_profiles(profile_id TEXT PRIMARY KEY, metric_retention_saturated INTEGER,
                change_retention_saturated INTEGER, change_sequence INTEGER);
            INSERT INTO runtime_history_profiles VALUES('p', 0, 0, 1);
            CREATE TABLE runtime_history_observations(record_key TEXT PRIMARY KEY, profile_id TEXT, ordinal INTEGER,
                item_id TEXT, owner_key TEXT, observed_at INTEGER, created_at INTEGER, payload BLOB);
            CREATE TABLE runtime_history_metric_samples(record_key TEXT PRIMARY KEY, profile_id TEXT, ordinal INTEGER,
                item_id TEXT, owner_key TEXT, recorded_at INTEGER, payload BLOB);
            CREATE TABLE runtime_history_changes(profile_id TEXT, ordinal INTEGER, change_id TEXT, created_at INTEGER,
                payload BLOB, PRIMARY KEY(profile_id, ordinal));
            CREATE TABLE core_mutation_journal(logical_id TEXT PRIMARY KEY, operation TEXT, fingerprint TEXT,
                payload_sha256 TEXT, payload BLOB, state TEXT, created_unix_ms INTEGER, expires_unix_ms INTEGER,
                dedupe_until_unix_ms INTEGER, reservation_lineage TEXT, reservation_generation INTEGER,
                terminal_lineage TEXT, terminal_generation INTEGER, completed_unix_ms INTEGER,
                error_code TEXT, error_message TEXT, result BLOB, result_sha256 TEXT,
                migrated_profile_source_name TEXT, installed_generation INTEGER);
            CREATE TABLE core_mutation_journal_history AS SELECT *, 0 AS superseded_generation FROM core_mutation_journal;
        """)
        db.execute("INSERT INTO core_business_state VALUES(1, ?)", (json.dumps(business).encode(),))
        db.execute("INSERT INTO runtime_history_observations VALUES('obs', 'p', 0, 'item', 'owner', 10, 11, ?)", (PRIVATE_VALUE.encode(),))
        db.execute("INSERT INTO runtime_history_metric_samples VALUES('metric', 'p', 0, 'item', 'owner', 10, ?)", (PRIVATE_VALUE.encode(),))
        db.execute("INSERT INTO runtime_history_changes VALUES('p', 0, 'change', 10, ?)", (PRIVATE_VALUE.encode(),))
        db.execute("INSERT INTO core_mutation_journal VALUES('command', 'repair', 'fp', 'sha', ?, 'committed', 1, 5, 9,"
                   " 'core-lineage', 1, 'core-lineage', 3, 3, '', '', ?, 'result-sha', '', 3)",
                   (PRIVATE_VALUE.encode(), b"original-receipt"))
    with sqlite3.connect(root / "no_backup" / "netpilot-platform-state-v1.db") as db:
        db.executescript("""
            CREATE TABLE platform_preferences(singleton INTEGER, language_tag TEXT, smart_routing INTEGER,
                generation INTEGER, quick_settings_hint_acknowledged INTEGER);
            INSERT INTO platform_preferences VALUES(1, 'zh', 1, 2, 1);
            CREATE TABLE platform_meta(singleton INTEGER, host_lineage TEXT, schema_version INTEGER,
                host_generation INTEGER, dedupe_floor_unix_ms INTEGER, effect_history_floor_unix_ms INTEGER);
            INSERT INTO platform_meta VALUES(1, 'host-lineage', 1, 2, 0, 0);
            CREATE TABLE routing_policy_handoff(singleton INTEGER, state TEXT, legacy_smart_routing INTEGER,
                legacy_preferences_generation INTEGER, legacy_host_lineage TEXT, legacy_host_generation INTEGER,
                core_mutation_logical_id TEXT, core_state_lineage TEXT, core_state_generation INTEGER,
                adoption_witness_sha256 TEXT);
            INSERT INTO routing_policy_handoff VALUES(1, 'complete', 1, 1, 'host-lineage', 1, 'adoption-id', 'core-lineage', 3, 'witness');
            CREATE TABLE host_commands(logical_id TEXT PRIMARY KEY, operation TEXT, payload_fingerprint TEXT,
                canonical_payload BLOB, state TEXT, phase TEXT, created_unix_ms INTEGER, expires_unix_ms INTEGER,
                updated_unix_ms INTEGER, terminal_unix_ms INTEGER, result_json TEXT);
            CREATE TABLE host_command_effects(effect_id TEXT PRIMARY KEY, command_logical_id TEXT, command_ordinal INTEGER,
                command_operation TEXT, command_payload_fingerprint TEXT, command_created_unix_ms INTEGER,
                command_expires_unix_ms INTEGER, kind TEXT, created_unix_ms INTEGER,
                state TEXT, attempt INTEGER, lease_owner TEXT, lease_until_unix_ms INTEGER, detail TEXT);
            INSERT INTO host_command_effects VALUES('effect', 'host-command', 0, 'start', 'fp', 1, 9, 'start_native_tunnel', 1,
                'claimed', 1, 'old-process', 9, 'pending');
            CREATE TABLE host_command_effect_manifests(command_logical_id TEXT PRIMARY KEY, command_operation TEXT,
                command_payload_fingerprint TEXT, command_created_unix_ms INTEGER, command_expires_unix_ms INTEGER,
                effect_count INTEGER, last_ordinal INTEGER);
            INSERT INTO host_command_effect_manifests VALUES('host-command', 'start', 'fp', 1, 9, 1, 0);
        """)
        db.execute("INSERT INTO host_commands VALUES('host-command', 'start', 'fp', ?, 'running', 'starting', 1, 9, 2, 0, NULL)", (PRIVATE_VALUE.encode(),))
        db.execute("INSERT INTO host_commands VALUES('terminal', 'stop', 'fp2', ?, 'committed', 'complete', 1, 9, 3, 3, ?)",
                   (PRIVATE_VALUE.encode(), PRIVATE_VALUE))
    for relative in ("netpilot-rule-drafts/documents.pb", "netpilot-target-intent/intent.pb"):
        path = root / "no_backup" / relative
        path.parent.mkdir(parents=True)
        path.write_bytes(("mock-file-not-protobuf:" + PRIVATE_VALUE).encode())
    return business


def core_database(root):
    return root / "no_backup" / "netpilot" / "netpilot-runtime-history.sqlite3"


def save_business(root, business):
    with sqlite3.connect(core_database(root)) as db:
        db.execute("UPDATE core_business_state SET payload=?", (json.dumps(business).encode(),))


def evidence(root, apk="old"):
    return {"serial": "mock-device", "installed_apk_sha256": apk, **read_projection(root)}


class AndroidUpgradeRetentionTest(unittest.TestCase):
    def assert_redacted_failure(self, before, after):
        with self.assertRaises(RetentionError) as caught:
            verify_retention(before, after, "new")
        self.assertNotIn(PRIVATE_VALUE, str(caught.exception))
        self.assertNotIn("never-export-this", str(caught.exception))

    def test_startup_check_default_and_opt_out_retention(self):
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            create_snapshot(root)
            before = evidence(root)
            host = root / "no_backup" / "netpilot-platform-state-v1.db"
            with sqlite3.connect(host) as db:
                db.execute("ALTER TABLE platform_preferences ADD COLUMN startup_self_test_disabled INTEGER NOT NULL DEFAULT 0")
                db.execute("PRAGMA user_version=14")
            enabled = evidence(root)
            self.assertEqual(before["preferences_sha256"], enabled["preferences_sha256"])
            with sqlite3.connect(host) as db:
                db.execute("UPDATE platform_preferences SET startup_self_test_disabled=1")
            disabled = evidence(root)
            self.assertNotEqual(enabled["preferences_sha256"], disabled["preferences_sha256"])
            with self.assertRaises(RetentionError):
                verify_runtime_retention(disabled, enabled, "old")

    def test_same_apk_runtime_retention_does_not_prove_upgrade(self):
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            create_snapshot(root)
            before = evidence(root)
            after = evidence(root)
            verify_runtime_retention(before, after, "old")
            with self.assertRaisesRegex(RetentionError, "unchanged APK"):
                verify_retention(before, after, "old")
            for old_apk, new_apk, requested in (("old", "new", "new"), ("old", "old", "wrong"), ("new", "old", "old")):
                with self.subTest(apks=(old_apk, new_apk, requested)), self.assertRaises(RetentionError):
                    verify_runtime_retention({**before, "installed_apk_sha256": old_apk},
                                             {**after, "installed_apk_sha256": new_apk}, requested)
            with self.assertRaisesRegex(RetentionError, "unchanged Core schema"):
                verify_runtime_retention(before, {**after, "core_schema": after["core_schema"] + 1}, "old")

    def test_runtime_retention_keeps_configuration_authority_history_and_evidence_guards(self):
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            create_snapshot(root)
            before = evidence(root)
            for key in ("evidence_version", "profile_bodies_verified", "protected_configuration", "core_identity",
                        "core_history", "host_history", "metadata_counters", "protected_authority", "private_documents",
                        "preferences_sha256", "routing_policy_handoff_sha256", "serial"):
                after = copy.deepcopy(before)
                del after[key]
                with self.subTest(missing=key), self.assertRaises(RetentionError):
                    verify_runtime_retention(before, after, "old")
            for key in ("protected_configuration", "core_identity", "core_history", "host_history", "protected_authority"):
                after = copy.deepcopy(before)
                after[key] = {}
                with self.subTest(lost=key), self.assertRaises(RetentionError):
                    verify_runtime_retention(before, after, "old")
            for key, value in (("profile_bodies_verified", False), ("preferences_sha256", "changed"),
                               ("serial", "another-device"), ("routing_policy_handoff_sha256", "changed"),
                               ("captured_unix_ms", before["captured_unix_ms"] - 1), ("profile_count", 0)):
                with self.subTest(changed=key), self.assertRaises(RetentionError):
                    verify_runtime_retention(before, {**before, key: value}, "old")

    def test_runtime_cli_reports_runtime_only(self):
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            create_snapshot(root)
            apk = root / "same.apk"
            apk.write_bytes(b"same-runtime-artifact")
            before = evidence(root, hashlib.sha256(apk.read_bytes()).hexdigest())
            baseline, output = root / "before.json", root / "after.json"
            baseline.write_text(json.dumps(before))
            stdout = io.StringIO()
            with patch("sys.argv", ["retention", "verify-runtime", "--serial", "mock-device", "--before", str(baseline),
                                    "--apk", str(apk), "--out", str(output)]), \
                    patch("scripts.android_upgrade_retention.capture", return_value=copy.deepcopy(before)), redirect_stdout(stdout):
                self.assertEqual(0, main())
            saved = json.loads(output.read_text())
            self.assertEqual("passed", saved["retained_runtime"])
            self.assertNotIn("retained_upgrade", saved)
            self.assertIn("retained_runtime=passed", stdout.getvalue())
            self.assertNotIn("android_upgrade_retention=passed", stdout.getvalue())
            self.assertNotIn(PRIVATE_VALUE, stdout.getvalue())

    def private_archive_bytes(self, root):
        result = io.BytesIO()
        with tarfile.open(fileobj=result, mode="w") as archive:
            archive.add(root / "no_backup", arcname="no_backup")
        return result.getvalue()

    def fake_adb_process(self, archive_bytes, apk_sha):
        def run(command, **kwargs):
            operation = command[3:]
            if operation == ["shell", "pidof", "app.netpilot.android"]:
                return subprocess.CompletedProcess(command, 1, b"", b"")
            if operation == ["shell", "dumpsys", "activity", "processes"]:
                return subprocess.CompletedProcess(command, 0,
                    b"ACTIVITY MANAGER RUNNING PROCESSES (dumpsys activity processes)\n", b"")
            if operation == ["shell", "ps", "-A", "-o", "PID,NAME"]:
                return subprocess.CompletedProcess(command, 0, b"PID NAME\n1 init\n", b"")
            if operation == ["shell", "dumpsys", "activity", "services", "app.netpilot.android"]:
                return subprocess.CompletedProcess(command, 0,
                    b"ACTIVITY MANAGER SERVICES (dumpsys activity services)\n  (nothing)\n", b"")
            if operation == ["shell", "am", "force-stop", "app.netpilot.android"]:
                return subprocess.CompletedProcess(command, 0, b"", b"")
            if operation == ["shell", "pm", "path", "app.netpilot.android"]:
                return subprocess.CompletedProcess(command, 0, b"package:/data/app/mock/base.apk\n", b"")
            if operation == ["shell", "sha256sum", "/data/app/mock/base.apk"]:
                return subprocess.CompletedProcess(command, 0, (apk_sha + "  /data/app/mock/base.apk\n").encode(), b"")
            self.assertEqual(["exec-out", "run-as", "app.netpilot.android", "tar", "-cf", "-", "no_backup"], operation)
            kwargs["stdout"].write(archive_bytes)
            return subprocess.CompletedProcess(command, 0, b"", b"")
        return run

    def test_active_target_capture_fails_before_force_stop_or_private_export(self):
        with tempfile.TemporaryDirectory() as temporary:
            output = Path(temporary)/"private.tar"
            calls = []
            def active(command, **kwargs):
                calls.append(command[3:])
                return subprocess.CompletedProcess(command, 0, b"12345\n", b"")
            with patch("scripts.android_upgrade_retention.subprocess.run", side_effect=active):
                with self.assertRaisesRegex(RetentionError, "already idle target"):
                    capture("mock-adb", "mock-device", output)
            self.assertEqual([["shell", "pidof", "app.netpilot.android"]], calls)
            self.assertFalse(output.exists())

    def test_optional_capture_preserves_exact_validated_archive0600_and_hash_binding(self):
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary); source = root / "source"; create_snapshot(source)
            raw = self.private_archive_bytes(source); output = root / "private.tar"
            with patch("scripts.android_upgrade_retention.subprocess.run", side_effect=self.fake_adb_process(raw, "a" * 64)):
                saved = capture("mock-adb", "mock-device", output)
            self.assertEqual(raw, output.read_bytes())
            self.assertEqual(0o600, output.stat().st_mode & 0o777)
            self.assertEqual({"sha256": hashlib.sha256(raw).hexdigest(), "size_bytes": len(raw)}, saved["private_archive"])
            self.assertEqual("a" * 64, saved["installed_apk_sha256"])
            self.assertEqual(evidence(source)["configuration_sha256"], saved["configuration_sha256"])
            self.assertNotIn(PRIVATE_VALUE, json.dumps(saved))
            self.assertFalse(list(root.glob(".netpilot-private-*")))

    def test_default_capture_retains_no_archive_and_has_no_optional_metadata(self):
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary); create_snapshot(root)
            raw = self.private_archive_bytes(root)
            with patch("scripts.android_upgrade_retention.subprocess.run", side_effect=self.fake_adb_process(raw, "b" * 64)), \
                    patch("scripts.android_upgrade_retention.persist_private_archive") as persist:
                saved = capture("mock-adb", "mock-device")
            persist.assert_not_called()
            self.assertNotIn("private_archive", saved)
            self.assertFalse((root / "private.tar").exists())

    def test_archive_bad_existing_symlink_and_parent_paths_are_rejected_before_adb(self):
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            existing = root / "existing.tar"; existing.write_bytes(b"original-private-evidence")
            link = root / "link.tar"; link.symlink_to(existing)
            parent_link = root / "parent-link"; parent_link.symlink_to(root, target_is_directory=True)
            missing_link = root / "dangling.tar"; missing_link.symlink_to(root / "missing")
            targets = [existing, link, missing_link, parent_link / "new.tar", root / "absent-parent" / "new.tar",
                       root / "child" / ".." / "escaped.tar", root]
            for target in targets:
                with self.subTest(target=target.name), patch("scripts.android_upgrade_retention.subprocess.run") as adb:
                    with self.assertRaises((RetentionError, OSError)):
                        capture("mock-adb", "mock-device", target)
                    adb.assert_not_called()
            self.assertEqual(b"original-private-evidence", existing.read_bytes())
            self.assertFalse((root / "new.tar").exists())
            self.assertFalse((root / "escaped.tar").exists())

    def test_cli_rejects_output_aliases_existing_and_symlink_before_capture(self):
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            before = root / "before.json"; before.write_text("original-baseline")
            apk = root / "main.apk"; apk.write_bytes(b"original-apk")
            out = root / "after.json"; archive = root / "private.tar"
            link = root / "output-link"; link.symlink_to(before)
            parent_link = root / "linked-parent"; parent_link.symlink_to(root, target_is_directory=True)
            cases = [
                ["--out", str(before)], ["--out", str(link)], ["--out", str(parent_link / "new.json")],
                ["--out", str(out), "--private-archive-out", str(out)],
                ["--out", str(out), "--private-archive-out", str(before)],
                ["--out", str(out), "--private-archive-out", str(apk)],
                ["--out", str(out), "--before", str(apk)],
            ]
            for options in cases:
                stdout = io.StringIO()
                with self.subTest(options=options), patch("sys.argv", ["retention", "verify-runtime", "--serial", "mock-device",
                        "--before", str(before), "--apk", str(apk)] + options), \
                        patch("scripts.android_upgrade_retention.capture") as captured, redirect_stdout(stdout):
                    self.assertEqual(2, main())
                    captured.assert_not_called()
                self.assertNotIn("=passed", stdout.getvalue())
            self.assertEqual("original-baseline", before.read_text())
            self.assertEqual(b"original-apk", apk.read_bytes())
            self.assertFalse(out.exists()); self.assertFalse(archive.exists())

    def test_optional_archive_runtime_failure_retains_raw_but_no_output_or_pass(self):
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary); source = root / "source"; create_snapshot(source)
            apk = root / "main.apk"; apk.write_bytes(b"same-artifact")
            sha = hashlib.sha256(apk.read_bytes()).hexdigest()
            before = evidence(source, sha)
            baseline = root / "before.json"; baseline.write_text(json.dumps(before))
            original_baseline = baseline.read_bytes()
            with sqlite3.connect(core_database(source)) as db:
                db.execute("DELETE FROM runtime_history_observations")
            raw = self.private_archive_bytes(source)
            archive, output = root / "after-private.tar", root / "after.json"
            stdout = io.StringIO()
            with patch("sys.argv", ["retention", "verify-runtime", "--serial", "mock-device", "--before", str(baseline),
                    "--apk", str(apk), "--out", str(output), "--private-archive-out", str(archive)]), \
                    patch("scripts.android_upgrade_retention.subprocess.run", side_effect=self.fake_adb_process(raw, sha)), redirect_stdout(stdout):
                self.assertEqual(2, main())
            self.assertEqual(raw, archive.read_bytes())
            self.assertEqual(0o600, archive.stat().st_mode & 0o777)
            self.assertEqual(original_baseline, baseline.read_bytes())
            self.assertFalse(output.exists())
            self.assertIn("retained_runtime=failed:", stdout.getvalue())
            self.assertIn("private_archive_sha256=" + hashlib.sha256(raw).hexdigest(), stdout.getvalue())
            self.assertIn("private_archive_size_bytes=" + str(len(raw)), stdout.getvalue())
            self.assertNotIn("=passed", stdout.getvalue())
            self.assertNotIn(PRIVATE_VALUE, stdout.getvalue())

    def test_malicious_or_projection_invalid_archive_is_not_persisted(self):
        for name, kind in (("../private-escape", tarfile.REGTYPE), ("no_backup/symlink", tarfile.SYMTYPE),
                           ("/absolute", tarfile.REGTYPE), ("no_backup/incomplete", tarfile.REGTYPE)):
            with self.subTest(name=name), tempfile.TemporaryDirectory() as temporary:
                root = Path(temporary); out = root / "private.tar"; data = io.BytesIO()
                with tarfile.open(fileobj=data, mode="w") as archive:
                    member = tarfile.TarInfo(name); member.type = kind
                    if kind == tarfile.SYMTYPE: member.linkname = "/etc/passwd"
                    else: member.size = 1
                    archive.addfile(member, None if kind == tarfile.SYMTYPE else io.BytesIO(b"x"))
                with patch("scripts.android_upgrade_retention.subprocess.run", side_effect=self.fake_adb_process(data.getvalue(), "c" * 64)):
                    with self.assertRaises((RetentionError, OSError, sqlite3.Error)):
                        capture("mock-adb", "mock-device", out)
                self.assertFalse(out.exists()); self.assertFalse(list(root.glob(".netpilot-private-*")))

    def test_archive_byte_limit_and_source_change_fail_without_publishing(self):
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary); source = root / "source"; create_snapshot(source)
            raw = self.private_archive_bytes(source); out = root / "private.tar"
            with patch("scripts.android_upgrade_retention.subprocess.run", side_effect=self.fake_adb_process(raw, "d" * 64)), \
                    patch("scripts.android_upgrade_retention.MAX_ARCHIVE", len(raw) - 1):
                with self.assertRaises(RetentionError): capture("mock-adb", "mock-device", out)
            self.assertFalse(out.exists())
            from scripts.android_upgrade_retention import read_projection as real_projection
            def mutate_after_projection(extracted):
                projected = real_projection(extracted)
                (extracted / "private.tar").write_bytes(raw + b"changed-after-validation")
                return projected
            with patch("scripts.android_upgrade_retention.subprocess.run", side_effect=self.fake_adb_process(raw, "d" * 64)), \
                    patch("scripts.android_upgrade_retention.read_projection", side_effect=mutate_after_projection):
                with self.assertRaisesRegex(RetentionError, "archive bytes changed"):
                    capture("mock-adb", "mock-device", out)
            self.assertFalse(out.exists()); self.assertFalse(list(root.glob(".netpilot-private-*")))

    def test_archive_exclusive_publish_preserves_a_destination_created_during_capture(self):
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary); source = root / "source"; create_snapshot(source)
            raw = self.private_archive_bytes(source); out = root / "private.tar"
            from scripts.android_upgrade_retention import read_projection as real_projection
            def destination_race(extracted):
                result = real_projection(extracted)
                out.write_bytes(b"new-unrelated-private-evidence")
                return result
            with patch("scripts.android_upgrade_retention.subprocess.run", side_effect=self.fake_adb_process(raw, "e" * 64)), \
                    patch("scripts.android_upgrade_retention.read_projection", side_effect=destination_race):
                with self.assertRaises(FileExistsError): capture("mock-adb", "mock-device", out)
            self.assertEqual(b"new-unrelated-private-evidence", out.read_bytes())
            self.assertFalse(list(root.glob(".netpilot-private-*")))

    def test_reads_blob_layout_and_exports_only_hashes_and_public_metadata(self):
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            create_snapshot(root)
            projection = evidence(root)
            self.assertEqual(1, projection["profile_count"])
            self.assertTrue(projection["profile_bodies_verified"])
            self.assertNotIn(PRIVATE_VALUE, json.dumps(projection))
            self.assertNotIn("first-edge", json.dumps(projection))
            self.assertEqual("present", projection["private_documents"]["target_intent"]["state"])
            blob = next((root / "no_backup/netpilot/profile-content/blobs").iterdir())
            blob.write_bytes(b"corrupted")
            with self.assertRaises(RetentionError) as caught:
                read_projection(root)
            self.assertNotIn(PRIVATE_VALUE, str(caught.exception))

    def test_restored_null_overlay_is_empty_but_lost_existing_overlay_still_fails(self):
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            create_snapshot(root)
            before = evidence(root)
            core = root / "no_backup/netpilot/netpilot-runtime-history.sqlite3"
            with sqlite3.connect(core) as db:
                business = json.loads(db.execute(
                    "SELECT payload FROM core_business_state WHERE singleton=1").fetchone()[0])
                business["rule_overlays"]["p"] = None
                db.execute("UPDATE core_business_state SET payload=? WHERE singleton=1",
                           (json.dumps(business).encode(),))
            empty = evidence(root)
            self.assertEqual(0, empty["rule_count"])
            self.assertEqual(digest(None),
                             empty["protected_configuration"]["rule_overlays"][digest("p")])
            verify_runtime_retention(empty, copy.deepcopy(empty), empty["installed_apk_sha256"])
            # Counting a null collection as empty must not normalize away the
            # immutable difference when a previously saved overlay was lost.
            with self.assertRaises(RetentionError):
                verify_runtime_retention(before, empty, empty["installed_apk_sha256"])

    def test_projection_tracks_inert_editing_data_but_not_derived_runtime_cache(self):
        original = {"profiles": {"p": {"profile": {"id": "p", "source_name": PRIVATE_VALUE},
                    "content_ref": {}, "repair_inputs": {"scoped_items": ["original-recipe"]},
                    "transfer_controls": {"paused": True}}}, "decision_cache": {"p": ["old telemetry"]}}
        before = digest(configuration_projection(original))
        original["decision_cache"] = {"p": ["different telemetry"]}
        self.assertEqual(before, digest(configuration_projection(original)))
        for field in ("repair_inputs", "transfer_controls", "subscription", "history"):
            modified = copy.deepcopy(original)
            modified["profiles"]["p"][field] = "lost-edit-data"
            self.assertNotEqual(before, digest(configuration_projection(modified)))

    def test_editing_authority_provenance_and_use_loss_or_mutation_is_rejected(self):
        def edits(value):
            return [value["profiles"]["p"]["repair_inputs"], value["profiles"]["p"]["transfer_controls"],
                    value["routing_policy_authority"], value["enhancement_grants"]["slots"][0]["record"],
                    value["runtime_persistent_repairs"]["records"][0]["record"],
                    value["runtime_persistent_repairs"]["records"][1]["scoped"],
                    value["runtime_temporary_target_routes"]["records"][0]["source_observation"],
                    value["runtime_persistent_repairs"]["records"][1]["scoped_recent_uses"][0]]
        for index in range(8):
            with self.subTest(case=index), tempfile.TemporaryDirectory() as temporary:
                root = Path(temporary)
                business = create_snapshot(root)
                before = evidence(root)
                edits(business)[index]["mutated"] = PRIVATE_VALUE
                save_business(root, business)
                self.assert_redacted_failure(before, evidence(root, "new"))
        for field in ("enhancement_grants", "runtime_persistent_repairs", "runtime_temporary_target_routes"):
            with self.subTest(loss=field), tempfile.TemporaryDirectory() as temporary:
                root = Path(temporary)
                business = create_snapshot(root)
                before = evidence(root)
                del business[field]
                save_business(root, business)
                self.assert_redacted_failure(before, evidence(root, "new"))

    def test_existing_sqlite_identity_payload_and_terminal_receipt_cannot_disappear_or_change(self):
        for database, table, field in (
            ("core", "runtime_history_observations", "payload"),
            ("core", "runtime_history_metric_samples", "payload"),
            ("core", "runtime_history_changes", "payload"),
            ("core", "runtime_history_profiles", "profile_id"),
            ("core", "runtime_history_meta", "lineage"),
            ("core", "core_mutation_journal", "payload"),
            ("core", "core_mutation_journal", "result"),
            ("host", "host_commands", "canonical_payload"),
            ("host", "host_commands", "result_json"),
            ("host", "host_command_effects", "command_payload_fingerprint"),
            ("host", "host_command_effect_manifests", "command_operation"),
        ):
            for operation in ("delete", "mutate"):
                with self.subTest(table=table, field=field, operation=operation), tempfile.TemporaryDirectory() as temporary:
                    root = Path(temporary)
                    create_snapshot(root)
                    before = evidence(root)
                    path = core_database(root) if database == "core" else root / "no_backup/netpilot-platform-state-v1.db"
                    with sqlite3.connect(path) as db:
                        db.execute(f"DELETE FROM {table}" if operation == "delete" else f"UPDATE {table} SET {field}=?",
                                   () if operation == "delete" else ("changed-" + PRIVATE_VALUE,))
                    try:
                        after = evidence(root, "new")
                    except RetentionError as error:
                        self.assertNotIn(PRIVATE_VALUE, str(error))
                    else:
                        self.assert_redacted_failure(before, after)

    def test_document_absence_is_explicit_and_both_absence_and_present_bytes_are_protected(self):
        for relative, key in (("netpilot-rule-drafts/documents.pb", "rule_documents"),
                              ("netpilot-target-intent/intent.pb", "target_intent")):
            for operation in ("delete", "mutate", "create"):
                with self.subTest(key=key, operation=operation), tempfile.TemporaryDirectory() as temporary:
                    root = Path(temporary)
                    create_snapshot(root)
                    path = root / "no_backup" / relative
                    if operation == "create":
                        path.unlink()
                    before = evidence(root)
                    self.assertEqual("absent" if operation == "create" else "present", before["private_documents"][key]["state"])
                    if operation == "delete":
                        path.unlink()
                    else:
                        path.write_bytes(b"changed-mock-document")
                    self.assert_redacted_failure(before, evidence(root, "new"))

    def test_schema_and_generation_advance_new_rows_and_open_lease_recovery_are_allowed(self):
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            create_snapshot(root)
            before = evidence(root)
            with sqlite3.connect(core_database(root)) as db:
                db.execute("UPDATE core_state_meta SET state_schema=29, storage_schema=2, generation=4, mutation_journal_generation=5")
                db.execute("INSERT INTO runtime_history_observations VALUES('new-obs', 'p', 1, 'new-item', 'owner', 12, 12, ?)", (b"new",))
                db.execute("ALTER TABLE runtime_history_observations ADD COLUMN future_metadata INTEGER DEFAULT 0")
                db.execute("INSERT INTO core_mutation_journal_history SELECT *, 4 FROM core_mutation_journal")
                db.execute("DELETE FROM core_mutation_journal")
                db.execute("ALTER TABLE core_mutation_journal_history ADD COLUMN future_receipt_metadata INTEGER DEFAULT 0")
            with sqlite3.connect(root / "no_backup/netpilot-platform-state-v1.db") as db:
                db.execute("UPDATE platform_meta SET schema_version=11, host_generation=3, dedupe_floor_unix_ms=1")
                db.execute("UPDATE host_commands SET state='unknown', phase='recovery', updated_unix_ms=4 WHERE logical_id='host-command'")
                db.execute("UPDATE host_command_effects SET state='unknown', lease_owner='new-process', lease_until_unix_ms=10, detail='recovery'")
                db.execute("UPDATE host_command_effect_manifests SET effect_count=2, last_ordinal=1")
                db.execute("INSERT INTO host_commands VALUES('new-command', 'stop', 'new-fp', ?, 'committed', 'complete', 2, 9, 4, 4, 'new-receipt')", (b"new",))
            verify_retention(before, evidence(root, "new"), "new")

    def test_core_pending_checkpoint_versions_may_normalize_but_original_admission_remains(self):
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            create_snapshot(root)
            with sqlite3.connect(core_database(root)) as db:
                db.execute("INSERT INTO core_mutation_journal SELECT 'pending-command', operation, fingerprint, payload_sha256, payload,"
                           " 'running', created_unix_ms, expires_unix_ms, dedupe_until_unix_ms, reservation_lineage, reservation_generation,"
                           " '', 0, 0, '', '', X'', '', '', 3 FROM core_mutation_journal")
                db.execute("INSERT INTO core_mutation_journal_history SELECT *, 4 FROM core_mutation_journal WHERE logical_id='pending-command'")
            before = evidence(root)
            with sqlite3.connect(core_database(root)) as db:
                db.execute("DELETE FROM core_mutation_journal_history WHERE logical_id='pending-command'")
                db.execute("UPDATE core_mutation_journal SET state='reserved', installed_generation=4 WHERE logical_id='pending-command'")
            verify_retention(before, evidence(root, "new"), "new")
            with sqlite3.connect(core_database(root)) as db:
                db.execute("UPDATE core_mutation_journal SET payload=? WHERE logical_id='pending-command'", (b"lost-original-payload",))
            self.assert_redacted_failure(before, evidence(root, "new"))

    def test_schema_can_materialize_only_inert_legacy_pending_grant_metadata(self):
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            business = create_snapshot(root)
            original = business.pop("enhancement_grants")
            save_business(root, business)
            before = evidence(root)
            materialized = copy.deepcopy(original)
            materialized.update(epoch=1, clock_unix_ms=0, slots=[])
            business["enhancement_grants"] = materialized
            save_business(root, business)
            verify_retention(before, evidence(root, "new"), "new")
            business["enhancement_grants"] = original
            save_business(root, business)
            self.assert_redacted_failure(before, evidence(root, "new"))
            materialized["migration"]["p"]["state"] = "active"
            business["enhancement_grants"] = materialized
            save_business(root, business)
            self.assert_redacted_failure(before, evidence(root, "new"))

    def test_private_malformed_state_and_generic_cli_exception_are_redacted(self):
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            business = create_snapshot(root)
            business["enhancement_grants"]["slots"][0]["state"] = PRIVATE_VALUE
            save_business(root, business)
            with self.assertRaises(RetentionError) as caught:
                read_projection(root)
            self.assertNotIn(PRIVATE_VALUE, str(caught.exception))
            output = io.StringIO()
            with patch("sys.argv", ["retention", "capture", "--serial", "mock", "--out", str(root / "unused.json")]), \
                    patch("scripts.android_upgrade_retention.capture", side_effect=ValueError(PRIVATE_VALUE)), redirect_stdout(output):
                self.assertEqual(2, main())
            self.assertNotIn(PRIVATE_VALUE, output.getvalue())

    def test_narrow_permission_retirement_preserves_original_records_without_reactivation(self):
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            business = create_snapshot(root)
            before = evidence(root)
            persistent = business["runtime_persistent_repairs"]
            persistent.update(schema_version=2, epoch=4, clock_unix_ms=130)
            persistent["records"][0].update(state="needs_review", revision=4, changed_at_unix_ms=130)
            temporary = business["runtime_temporary_target_routes"]
            temporary.update(epoch=2, clock_unix_ms=130)
            temporary["records"][0].update(state="expired", revision=2, changed_at_unix_ms=130)
            grant = business["enhancement_grants"]
            grant["epoch"] = 4
            grant["slots"][0].update(state="needs_review", revision=4, reason="recovered_lineage_requires_review")
            save_business(root, business)
            retired = evidence(root, "new")
            verify_retention(before, retired, "new")
            for collection, index, state in (("runtime_persistent_repairs", 0, "enabled"),
                                              ("runtime_persistent_repairs", 1, "needs_review"),
                                              ("runtime_temporary_target_routes", 0, "active")):
                modified = copy.deepcopy(business)
                modified[collection]["records"][index]["state"] = state
                save_business(root, modified)
                self.assert_redacted_failure(retired, evidence(root, "new"))

    def test_no_broad_gc_deletion_or_unsupported_transition_allowance(self):
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            business = create_snapshot(root)
            before = evidence(root)
            with sqlite3.connect(core_database(root)) as db:
                db.execute("UPDATE core_state_meta SET mutation_dedupe_floor_unix_ms=1000000")
                db.execute("DELETE FROM core_mutation_journal")
            self.assert_redacted_failure(before, evidence(root, "new"))
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            business = create_snapshot(root)
            before = evidence(root)
            business["runtime_temporary_target_routes"]["records"][0].update(state="expired", revision=2, changed_at_unix_ms=110)
            save_business(root, business)
            self.assert_redacted_failure(before, evidence(root, "new"))

    def test_missing_extended_baseline_changed_apk_identity_and_counter_regression_fail(self):
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary)
            create_snapshot(root)
            before = evidence(root)
            after = evidence(root, "new")
            verify_retention(before, after, "new")
            for key in ("evidence_version", "protected_configuration", "private_documents", "core_history",
                        "host_history", "protected_authority", "metadata_counters", "routing_policy_handoff_sha256",
                        "captured_unix_ms", "profile_bodies_verified"):
                missing = copy.deepcopy(before)
                del missing[key]
                self.assert_redacted_failure(missing, after)
            for key, value in (("installed_apk_sha256", "wrong"), ("lineage_sha256", "forked"),
                               ("host_lineage_sha256", "reset"), ("preferences_sha256", "reset"),
                               ("core_schema", 12), ("profile_count", 0)):
                self.assert_redacted_failure(before, {**after, key: value})
            regressed = copy.deepcopy(after)
            regressed["metadata_counters"]["host"]["host_generation"] = 1
            self.assert_redacted_failure(before, regressed)
            with self.assertRaises(RetentionError):
                verify_retention(before, before, "old")

    def test_private_snapshot_rejects_links_and_path_escape(self):
        for name, kind in (("../escaped", tarfile.REGTYPE), ("no_backup/symlink", tarfile.SYMTYPE), ("/absolute", tarfile.REGTYPE)):
            with tempfile.TemporaryDirectory() as temporary:
                root = Path(temporary)
                archive = root / "fixture.tar"
                with tarfile.open(archive, "w") as stream:
                    member = tarfile.TarInfo(name)
                    member.type = kind
                    member.size = 1 if kind == tarfile.REGTYPE else 0
                    member.linkname = "/etc/passwd" if kind == tarfile.SYMTYPE else ""
                    stream.addfile(member, io.BytesIO(b"x") if member.size else None)
                with self.assertRaises(RetentionError):
                    unpack_private_snapshot(archive, root)


class IndependentHostGcWitnessTest(unittest.TestCase):
    """Synthetic protocol controls only; NOT real Android transaction evidence.

    Valid synthetic events exercise precise matching, never prove real Android
    transaction success. v2 evidence remains strict even with v3 after capture.
    """
    def prepare(self, root):
        create_snapshot(root)
        path = root / "no_backup/netpilot-platform-state-v1.db"
        with sqlite3.connect(path) as db:
            db.executescript("""
                DELETE FROM host_commands;
                DELETE FROM host_command_effects;
                DELETE FROM host_command_effect_manifests;
                ALTER TABLE host_command_effects ADD COLUMN updated_unix_ms INTEGER;
                ALTER TABLE host_command_effects ADD COLUMN terminal_unix_ms INTEGER;
                CREATE TABLE host_lifecycle_ownership(singleton INTEGER, execution_owner_logical_id TEXT,
                    reserved_stop_logical_id TEXT, blocking_owner_logical_id TEXT, blocking_effect_id TEXT);
                INSERT INTO host_lifecycle_ownership VALUES(1, NULL, NULL, NULL, NULL);
                CREATE TABLE artifact_lifecycle_state(singleton INTEGER, marker TEXT);
                INSERT INTO artifact_lifecycle_state VALUES(1, 'bounded-synthetic-state');
                UPDATE platform_meta SET schema_version=1, host_generation=2;
                PRAGMA user_version=12;
            """)
            db.executescript((Path(__file__).resolve().parents[2] /
                "ui/flutter/android/app/src/main/assets/android-platform-state-v12-host-gc.sql").read_text())
            for cid, created in (("old-terminal", 10), ("retained-terminal", 20)):
                db.execute("INSERT INTO host_commands VALUES(?, 'stop', 'fp', ?, 'committed', 'settled', ?, 90, ?, ?, ?)",
                    (cid, PRIVATE_VALUE.encode(), created, created + 2, created + 2, PRIVATE_VALUE))
                db.execute("INSERT INTO host_command_effects VALUES(?, ?, 1, 'stop', 'fp', ?, 90,"
                    " 'stop_native_tunnel', ?, 'succeeded', 1, NULL, NULL, ?, ?, ?)",
                    ("effect-" + cid, cid, created, created, PRIVATE_VALUE, created + 1, created + 1))
                db.execute("INSERT INTO host_command_effect_manifests VALUES(?, 'stop', 'fp', ?, 90, 1, 1)", (cid, created))
        return path

    def capture_model(self, root, when):
        captured = evidence(root)
        captured["captured_unix_ms"] = when
        with sqlite3.connect(root / "no_backup/netpilot-platform-state-v1.db") as db:
            captured["host_gc"] = host_gc_projection(db, lambda value: digest([digest(value)]))
        return captured

    def event(self, before):
        old = before["host_gc"]
        bundle = next(item["facts"] for item in old["bundles"].values() if item["facts"]["created_unix_ms"] == 10)
        return {"format_version": 1, "row_digest_version": 1,
            "eligibility": "reverse-gate-terminal-unpinned-oldest-prefix-v1",
            "recorded_unix_ms": 100100, "retain_until_unix_ms": 100100 + WINDOW_MS,
            "host_lineage_sha256": old["native_lineage_sha256"], "predecessor_generation": 2, "candidate_generation": 3,
            "before_command_floor": 0, "after_command_floor": 10,
            "before_effect_floor": 0, "after_effect_floor": 10,
            "removed_command_cutoff": 10, "removed_effect_cutoff": 10,
            "predecessor_command_count": 2, "predecessor_effect_count": 2,
            "candidate_command_count": 1, "candidate_effect_count": 1,
            "removed_command_count": 1, "removed_effect_count": 1,
            "retained_original_command_min": 20, "retained_original_effect_min": 20,
            "transaction_pin_count": 0, "transaction_pins": [], "pin_policy": "transaction-current-host-derived-v1",
            "ownership_row_sha256": old["context_row_sha256"]["host_lifecycle_ownership"],
            "artifact_lifecycle_row_sha256": old["context_row_sha256"]["artifact_lifecycle_state"],
            "bundles": [copy.deepcopy(bundle)]}

    def install_model_event(self, path, event):
        payload = json.dumps(event, separators=(",", ":"), ensure_ascii=False).encode()
        with sqlite3.connect(path) as db:
            db.execute("UPDATE platform_meta SET host_generation=?, dedupe_floor_unix_ms=?, effect_history_floor_unix_ms=?",
                (event["candidate_generation"], event["after_command_floor"], event["after_effect_floor"]))
            db.execute("INSERT INTO host_history_gc_witnesses VALUES(1, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
                (event["format_version"], event["recorded_unix_ms"], event["retain_until_unix_ms"], event["host_lineage_sha256"],
                 event["predecessor_generation"], event["candidate_generation"], len(payload), hashlib.sha256(payload).hexdigest(), payload))
            for table, column in (("host_command_effects", "command_logical_id"),
                    ("host_command_effect_manifests", "command_logical_id"), ("host_commands", "logical_id")):
                db.execute(f"DELETE FROM {table} WHERE {column}='old-terminal'")

    def test_typed_digest_matches_android_golden_and_separates_all_sqlite_types(self):
        self.assertEqual("745ab224369f8d8f107db8999234cf6807fa15be8c76e26661ededd0755cc126",
            host_row_digest("test_rows", {"c": "7", "a": None, "b": 7}))
        values = (None, 7, 7.0, "7", b"7", "", b"", -7, -7.0)
        self.assertEqual(len(values), len({host_row_digest("typed", {"a": value}) for value in values}))
        self.assertNotEqual(host_row_digest("first", {"a": 1}), host_row_digest("second", {"a": 1}))
        self.assertEqual(host_row_digest("typed", {"b": b"abc", "a": 7}), host_row_digest("typed", {"a": 7, "b": b"abc"}))
        self.assertNotEqual(host_row_digest("typed", {"a": 7}), host_row_digest("typed", {"a": 7, "extra": None}))
        for value in (True, float("inf"), float("nan"), 2 ** 63):
            with self.subTest(value_type=type(value).__name__), self.assertRaises(WitnessError):
                host_row_digest("typed", {"a": value})

    def test_exact_synthetic_match_is_only_host_bundle_and_existing_v2_stays_strict(self):
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary); path = self.prepare(root)
            before = self.capture_model(root, 100000)
            self.assertEqual(1, before["metadata_counters"]["host"]["schema_version"])
            self.assertEqual(12, before["host_gc"]["physical_database_version"])
            event = self.event(before); validate_event(event)
            self.install_model_event(path, event)
            after = self.capture_model(root, 100200)
            covered = allowed_gc(before, after)
            self.assertEqual({table: 1 for table in covered}, {table: len(keys) for table, keys in covered.items()})
            self.assertNotIn(PRIVATE_VALUE, json.dumps(before["host_gc"]))
            self.assertNotIn(PRIVATE_VALUE, json.dumps(after["host_gc"]))
            verify_runtime_retention(before, after, "old")
            # Existing v2 evidence never receives retrospective exceptions.
            with self.assertRaises(RetentionError):
                verify_runtime_retention({**before, "evidence_version": 2}, after, "old")
            with self.assertRaises(RetentionError):
                verify_runtime_retention({**before, "evidence_version": 2}, {**after, "evidence_version": 2}, "old")
            with self.assertRaises(RetentionError):
                verify_runtime_retention(before, {**after, "evidence_version": 2}, "old")

    def test_forged_original_bundle_digest_identity_state_time_membership_rejected(self):
        mutations = (
            lambda e: e["bundles"][0].update(row_sha256="a" * 64),
            lambda e: e["bundles"][0].update(manifest_row_sha256="b" * 64),
            lambda e: e["bundles"][0].update(identity_sha256="c" * 64),
            lambda e: e["bundles"][0].update(state="rejected_terminal"),
            lambda e: e["bundles"][0].update(updated_unix_ms=13),
            lambda e: e["bundles"][0].update(expires_unix_ms=91),
            lambda e: e["bundles"][0]["effects"][0].update(row_sha256="d" * 64),
            lambda e: e["bundles"][0]["effects"][0].update(identity_sha256="e" * 64),
            lambda e: e["bundles"][0]["effects"].clear(),
            lambda e: e.update(ownership_row_sha256="f" * 64),
            lambda e: e.update(artifact_lifecycle_row_sha256="0" * 64),
            lambda e: e.update(predecessor_command_count=3),
            lambda e: e.update(retained_original_effect_min=10),
            lambda e: e.update(retained_original_command_min=21),
            lambda e: e.update(retained_original_effect_min=21),
            lambda e: e.update(retained_original_command_min=None),
            lambda e: e.update(retained_original_effect_min=None),
            lambda e: e.update(candidate_command_count=2),
            lambda e: e.update(candidate_effect_count=2),
            lambda e: e.update(before_command_floor=1),
            lambda e: e.update(predecessor_generation=1, candidate_generation=2),
            lambda e: e.update(predecessor_generation=3, candidate_generation=5),
            lambda e: e.update(recorded_unix_ms=99999, retain_until_unix_ms=99999 + WINDOW_MS),
            lambda e: e.update(recorded_unix_ms=100201, retain_until_unix_ms=100201 + WINDOW_MS),
            lambda e: e.update(transaction_pin_count=1, transaction_pins=[{
                "reason": "Lifecycle", "target_kind": "command", "identity_sha256": e["bundles"][0]["identity_sha256"]}]),
        )
        for index, mutate in enumerate(mutations):
            with self.subTest(case=index), tempfile.TemporaryDirectory() as temporary:
                root = Path(temporary); path = self.prepare(root); before = self.capture_model(root, 100000)
                event = self.event(before); mutate(event)
                try:
                    self.install_model_event(path, event)
                    after = self.capture_model(root, 100200)
                    allowed_gc(before, after)
                except (WitnessError, RetentionError, sqlite3.IntegrityError) as error:
                    self.assertNotIn(PRIVATE_VALUE, str(error))
                else:
                    self.fail("a mismatched synthetic witness was accepted")

    def test_partial_bundle_removal_effect_rebinding_and_same_time_prefix_rejected(self):
        for mode in ("effect-retained", "manifest-retained", "effect-rebound", "retained-coincident", "retained-effect-old"):
            with self.subTest(mode=mode), tempfile.TemporaryDirectory() as temporary:
                root = Path(temporary); path = self.prepare(root)
                if mode in ("retained-coincident", "retained-effect-old"):
                    with sqlite3.connect(path) as db:
                        if mode == "retained-coincident":
                            db.execute("UPDATE host_commands SET created_unix_ms=10 WHERE logical_id='retained-terminal'")
                        else:
                            db.execute("UPDATE host_command_effects SET created_unix_ms=10 WHERE command_logical_id='retained-terminal'")
                before = self.capture_model(root, 100000); event = self.event(before)
                with sqlite3.connect(path) as db:
                    saved_effect = db.execute("SELECT * FROM host_command_effects WHERE command_logical_id='old-terminal'").fetchone()
                    saved_manifest = db.execute("SELECT * FROM host_command_effect_manifests WHERE command_logical_id='old-terminal'").fetchone()
                self.install_model_event(path, event)
                with sqlite3.connect(path) as db:
                    if mode in ("effect-retained", "effect-rebound"):
                        values = list(saved_effect)
                        if mode == "effect-rebound": values[1] = "retained-terminal"
                        db.execute("INSERT INTO host_command_effects VALUES(" + ",".join("?" for _ in values) + ")", values)
                    elif mode == "manifest-retained":
                        db.execute("INSERT INTO host_command_effect_manifests VALUES(" + ",".join("?" for _ in saved_manifest) + ")", saved_manifest)
                with self.assertRaises(WitnessError):
                    allowed_gc(before, self.capture_model(root, 100200))

    def test_witness_storage_bytes_json_format_and_aggregate_bounds_are_fail_closed(self):
        modes = ("digest", "length", "json", "duplicate-key", "unknown-field", "bool-version", "oversized", "too-many")
        for mode in modes:
            with self.subTest(mode=mode), tempfile.TemporaryDirectory() as temporary:
                root = Path(temporary); path = self.prepare(root); before = self.capture_model(root, 100000)
                self.install_model_event(path, self.event(before))
                # Throw-away model deliberately removes SQL guards to test the independent reader.
                with sqlite3.connect(path) as db:
                    row = list(db.execute("SELECT * FROM host_history_gc_witnesses").fetchone())
                    db.executescript("DROP TABLE host_history_gc_witnesses; CREATE TABLE host_history_gc_witnesses("
                        "event_id INTEGER, format_version INTEGER, recorded_unix_ms INTEGER, retain_until_unix_ms INTEGER, "
                        "host_lineage_sha256 TEXT, predecessor_generation INTEGER, candidate_generation INTEGER, "
                        "payload_bytes INTEGER, payload_sha256 TEXT, payload BLOB);")
                    if mode == "digest": row[8] = "a" * 64
                    elif mode == "length": row[7] += 1
                    elif mode == "json": row[9] = b"{broken"
                    elif mode == "duplicate-key": row[9] = row[9][:-1] + b',"format_version":1}'
                    elif mode in ("unknown-field", "bool-version"):
                        decoded = json.loads(row[9]); decoded["unexpected"] = "forbidden" if mode == "unknown-field" else None
                        if mode == "bool-version":
                            del decoded["unexpected"]; decoded["format_version"] = True
                        row[9] = json.dumps(decoded).encode()
                    elif mode == "oversized": row[9] = b" " * 1048577
                    if mode not in ("digest", "length"):
                        row[7], row[8] = len(row[9]), hashlib.sha256(row[9]).hexdigest()
                    copies = 4097 if mode == "too-many" else 1
                    for i in range(copies):
                        row[0] = i + 1
                        db.execute("INSERT INTO host_history_gc_witnesses VALUES(" + ",".join("?" for _ in row) + ")", row)
                with self.assertRaises((WitnessError, RetentionError)) as caught:
                    self.capture_model(root, 100200)
                self.assertNotIn(PRIVATE_VALUE, str(caught.exception))

    def test_protected_witness_disappearance_mutation_and_expiry_boundary(self):
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary); path = self.prepare(root); original = self.capture_model(root, 100000)
            self.install_model_event(path, self.event(original)); before = self.capture_model(root, 100200)
            after = copy.deepcopy(before); after["captured_unix_ms"] += 1
            after["host_gc"]["witnesses"].clear()
            until = next(iter(before["host_gc"]["witnesses"].values()))["event"]["retain_until_unix_ms"]
            for clock in (100201, until):
                after["captured_unix_ms"] = clock
                with self.assertRaises(WitnessError): allowed_gc(before, after)
            after["captured_unix_ms"] = until + 1
            self.assertEqual({table: set() for table in before["host_history"]}, allowed_gc(before, after))
            mutated = copy.deepcopy(before); next(iter(mutated["host_gc"]["witnesses"].values()))["row_sha256"] = "a" * 64
            with self.assertRaises(WitnessError): allowed_gc(before, mutated)
            expired = self.capture_model(root, until + 1)
            with self.assertRaises(WitnessError): allowed_gc(original, expired)

    def test_no_witness_floor_and_count_are_not_deletion_proof(self):
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary); path = self.prepare(root); before = self.capture_model(root, 100000)
            with sqlite3.connect(path) as db:
                db.execute("DELETE FROM host_commands WHERE logical_id='old-terminal'")
                db.execute("UPDATE platform_meta SET host_generation=100, dedupe_floor_unix_ms=10, effect_history_floor_unix_ms=10")
            with self.assertRaises(WitnessError): allowed_gc(before, self.capture_model(root, 100200))

    def test_physical_database_version_required_and_logical_format_cannot_substitute(self):
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary); path = self.prepare(root); before = self.capture_model(root, 100000)
            self.install_model_event(path, self.event(before)); after = self.capture_model(root, 100200)
            for physical in (None, 0, 1, 11, True, "12"):
                bad = copy.deepcopy(after)
                if physical is None:
                    del bad["host_gc"]["physical_database_version"]
                else:
                    bad["host_gc"]["physical_database_version"] = physical
                # Even a logical field claiming12 cannot prove physical upgrade.
                bad["metadata_counters"]["host"]["schema_version"] = 12
                with self.subTest(physical=physical), self.assertRaises(WitnessError): allowed_gc(before, bad)
            missing_before = copy.deepcopy(before); del missing_before["host_gc"]["physical_database_version"]
            with self.assertRaises(WitnessError): allowed_gc(missing_before, after)
            with sqlite3.connect(path) as db:
                db.executescript("PRAGMA user_version=11; UPDATE platform_meta SET schema_version=12;")
            captured_wrong = self.capture_model(root, 100200)
            self.assertEqual(11, captured_wrong["host_gc"]["physical_database_version"])
            with self.assertRaises(WitnessError): allowed_gc(before, captured_wrong)

    def test_physical11_no_witness_old_library_stays_strict_and_future12_migration_is_explicit(self):
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary); path = self.prepare(root)
            with sqlite3.connect(path) as db:
                db.executescript("DROP TABLE host_history_gc_witnesses; PRAGMA user_version=11;")
            before = self.capture_model(root, 100000)
            self.assertEqual(11, before["host_gc"]["physical_database_version"])
            self.assertFalse(before["host_gc"]["witness_table_present"])
            unchanged = self.capture_model(root, 100100)
            verify_runtime_retention(before, unchanged, "old")
            with sqlite3.connect(path) as db:
                db.execute("DELETE FROM host_commands WHERE logical_id='old-terminal'")
            missing = self.capture_model(root, 100200)
            with self.assertRaises(WitnessError): allowed_gc(before, missing)
            with self.assertRaises(RetentionError): verify_runtime_retention(before, missing, "old")
            with self.assertRaises(RetentionError):
                verify_runtime_retention({**before, "evidence_version": 2}, missing, "old")
        with tempfile.TemporaryDirectory() as temporary:
            root = Path(temporary); path = self.prepare(root)
            with sqlite3.connect(path) as db:
                db.executescript("DROP TABLE host_history_gc_witnesses; PRAGMA user_version=11;")
            before = self.capture_model(root, 100000)
            with sqlite3.connect(path) as db:
                db.executescript((Path(__file__).resolve().parents[2] /
                    "ui/flutter/android/app/src/main/assets/android-platform-state-v12-host-gc.sql").read_text())
                db.execute("PRAGMA user_version=12")
            self.install_model_event(path, self.event(before)); after = self.capture_model(root, 100200)
            self.assertEqual(1, after["metadata_counters"]["host"]["schema_version"])
            self.assertEqual(12, after["host_gc"]["physical_database_version"])
            self.assertEqual(1, len(allowed_gc(before, after)["host_commands"]))
            verify_runtime_retention(before, after, "old")




class AndroidCoreGCWitnessTest(unittest.TestCase):
    """Pure SQLite archive controls; actual producer atomicity is covered by Go tests."""
    def fixture(self, root):
        import re
        create_snapshot(root)
        source = (Path(__file__).resolve().parents[2] /
            'internal/appservice/core_mutation_gc_witness.go').read_text()
        schema = re.search(r'coreMutationGCWitnessSchema\s*=\s*`([^`]*)`', source).group(1)
        with sqlite3.connect(core_database(root)) as db:
            db.executescript(schema + '; PRAGMA user_version=6;')
        return core_database(root)

    def model(self, root, when, apk='old'):
        value = evidence(root, apk)
        value['captured_unix_ms'] = when
        return value

    def event(self, path):
        from scripts.android_core_gc_witness import row_digest, identity, receipt
        with sqlite3.connect(path) as db:
            db.row_factory = sqlite3.Row
            raw = dict(db.execute('SELECT * FROM core_mutation_journal').fetchone())
        row = {key: raw[key] for key in ('logical_id', 'operation', 'state', 'created_unix_ms',
            'expires_unix_ms', 'dedupe_until_unix_ms', 'completed_unix_ms', 'terminal_lineage',
            'terminal_generation')}
        row.update(source_table='core_mutation_journal', receipt_absent_after_commit=True,
            immutable_sha256=row_digest('identity', identity(raw)),
            receipt_sha256=row_digest('receipt', receipt(raw)))
        return dict(format_version=1, recorded_unix_ms=100100,
            retain_until_unix_ms=100100+WINDOW_MS, lineage='core-lineage',
            predecessor_generation=3, candidate_generation=4,
            before_journal_generation=4, after_journal_generation=5,
            before_floor_unix_ms=0, after_floor_unix_ms=1, rows=[row])

    def install(self, path, event, *, advance=True, delete=True):
        payload = json.dumps(event, separators=(',', ':'), ensure_ascii=False).encode()
        with sqlite3.connect(path) as db:
            if advance:
                db.execute('UPDATE core_state_meta SET generation=?,mutation_journal_generation=?,mutation_dedupe_floor_unix_ms=?',
                    (event['candidate_generation'], event['after_journal_generation'], event['after_floor_unix_ms']))
                db.execute('UPDATE runtime_history_meta SET generation=?', (event['candidate_generation'],))
            if delete:
                db.execute("DELETE FROM core_mutation_journal WHERE logical_id='command'")
            db.execute('INSERT INTO core_mutation_gc_witnesses(format_version,recorded_unix_ms,retain_until_unix_ms,lineage,predecessor_generation,candidate_generation,payload_bytes,payload_sha256,payload) VALUES(?,?,?,?,?,?,?,?,?)',
                (event['format_version'], event['recorded_unix_ms'], event['retain_until_unix_ms'],
                 event['lineage'], event['predecessor_generation'], event['candidate_generation'],
                 len(payload), hashlib.sha256(payload).hexdigest(), payload))

    def test_new_exact_expired_terminal_event_covers_only_original_receipt(self):
        from scripts.android_core_gc_witness import allowed_gc as allowed_core_gc
        with tempfile.TemporaryDirectory() as temporary:
            root=Path(temporary);path=self.fixture(root);before=self.model(root,100000)
            old_host=copy.deepcopy(before);old_host['evidence_version']=3
            downgraded=copy.deepcopy(before);downgraded['evidence_version']=2;downgraded['installed_apk_sha256']='new'
            with self.assertRaises(RetentionError):verify_retention(old_host,downgraded,'new')
            event=self.event(path);self.install(path,event);after=self.model(root,100200,'new')
            self.assertEqual({next(iter(before['core_history']['core_mutation_journal']['rows'])):
                set(next(iter(before['core_history']['core_mutation_journal']['rows'].values()))['receipt'])},
                allowed_core_gc(before,after))
            verify_retention(before,after,'new')
            # Neither older v3 nor v2 baseline can gain a Core exception later.
            for version in (2,3):
                old=copy.deepcopy(before);old['evidence_version']=version
                with self.assertRaises(RetentionError):verify_retention(old,after,'new')

    def test_absent_or_mismatched_witness_never_becomes_a_floor_exception(self):
        mutations = [
            lambda event:event['rows'][0].update(immutable_sha256='a'*64),
            lambda event:event['rows'][0].update(receipt_sha256='a'*64),
            lambda event:event['rows'][0].update(logical_id='cross-identity'),
            lambda event:event['rows'][0].update(operation='cross-operation'),
            lambda event:event['rows'][0].update(receipt_absent_after_commit=False),
            lambda event:event.update(lineage='cross-lineage'),
            lambda event:event.update(before_journal_generation=3),
            lambda event:event.update(before_floor_unix_ms=1),
            lambda event:event.update(recorded_unix_ms=99999,retain_until_unix_ms=99999+WINDOW_MS),
        ]
        for index, mutate in enumerate(mutations):
            with self.subTest(index=index),tempfile.TemporaryDirectory() as temporary:
                root=Path(temporary);path=self.fixture(root);before=self.model(root,100000)
                event=self.event(path);mutate(event);self.install(path,event)
                with self.assertRaises((RetentionError,ValueError)):
                    verify_retention(before,self.model(root,100200,'new'),'new')
        with tempfile.TemporaryDirectory() as temporary:
            root=Path(temporary);path=self.fixture(root);before=self.model(root,100000)
            with sqlite3.connect(path) as db:
                db.execute('DELETE FROM core_mutation_journal')
                db.execute('UPDATE core_state_meta SET generation=4,mutation_journal_generation=5,mutation_dedupe_floor_unix_ms=1')
            with self.assertRaises(RetentionError):verify_retention(before,self.model(root,100200,'new'),'new')

    def test_unknown_or_unexpired_receipts_cannot_be_covered(self):
        for unknown in (False,True):
            with self.subTest(unknown=unknown),tempfile.TemporaryDirectory() as temporary:
                root=Path(temporary);path=self.fixture(root)
                with sqlite3.connect(path) as db:
                    if unknown:db.execute("UPDATE core_mutation_journal SET state='unknown',terminal_generation=0,completed_unix_ms=0")
                    else:db.execute('UPDATE core_mutation_journal SET dedupe_until_unix_ms=200000')
                before=self.model(root,100000);event=self.event(path)
                if unknown:event['rows'][0].update(state='committed',terminal_generation=3,completed_unix_ms=3)
                self.install(path,event)
                with self.assertRaises((RetentionError,ValueError)):
                    verify_retention(before,self.model(root,100200,'new'),'new')

    def test_witness_without_matching_committed_transaction_is_rejected(self):
        with tempfile.TemporaryDirectory() as temporary:
            root=Path(temporary);path=self.fixture(root);before=self.model(root,100000)
            self.install(path,self.event(path),advance=False)
            with self.assertRaises(RetentionError):verify_retention(before,self.model(root,100200,'new'),'new')

    def test_witness_corruption_expiry_and_payload_bounds_fail_closed(self):
        from scripts.android_core_gc_witness import allowed_gc as allowed_core_gc, CoreGCError
        with tempfile.TemporaryDirectory() as temporary:
            root=Path(temporary);path=self.fixture(root);original=self.model(root,100000)
            event=self.event(path);self.install(path,event);before=self.model(root,100200)
            with sqlite3.connect(path) as db:db.execute('DELETE FROM core_mutation_gc_witnesses')
            for when in (event['retain_until_unix_ms']-1,event['retain_until_unix_ms']):
                with self.assertRaises(CoreGCError):allowed_core_gc(before,self.model(root,when))
            allowed_core_gc(before,self.model(root,event['retain_until_unix_ms']+1))
            with self.assertRaises(CoreGCError):allowed_core_gc(original,self.model(root,event['retain_until_unix_ms']+1))
        with tempfile.TemporaryDirectory() as temporary:
            root=Path(temporary);path=self.fixture(root);self.install(path,self.event(path))
            with sqlite3.connect(path) as db:db.execute("UPDATE core_mutation_gc_witnesses SET payload_sha256=?",('0'*64,))
            with self.assertRaises(RetentionError):self.model(root,100200)

    def test_core_typed_digest_matches_actual_Go_domain_and_separates_types(self):
        from scripts.android_core_gc_witness import row_digest
        self.assertEqual('6e095228ac1335da80787b996fbea32ce80df489bdec17144619715ff2d6663f',row_digest('golden',{'a':None,'b':7,'c':'7','d':b'7'}))
        self.assertEqual(6,len({row_digest('golden',{'x':value}) for value in (None,7,7.0,'7',b'7',b'')}))


class OwnedTerminalCapacityRetentionTest(unittest.TestCase):
    """Self-contained host SQLite fixtures; real 9cd6 archives are audited separately."""
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.root = Path(self.tmp.name)
        self.lineage = "s1:" + "a" * 32
        self.before_root, self.after_root = self.root / "before", self.root / "after"
        self.original = create_snapshot(self.before_root)
        self.original["enhancement_grants"].update(epoch=200, clock_unix_ms=200, migration={})
        self.original["enhancement_grants"]["slots"] += [self.slot("old-a", 1, 2), self.slot("old-b", 2, 3)]
        self.original["enhancement_grants"]["slots"] += [
            {"profile_id": "unknown-" + str(i), "scope_sha256": "scope-" + str(i), "revision": i + 4,
             "state": "revoked", "reason": "original", "changed_at_unix_ms": 50, "record": {"id": "unrelated-" + str(i)}}
            for i in range(126)]
        import shutil
        shutil.copytree(self.before_root, self.after_root)
        self.after_business = copy.deepcopy(self.original)
        new = [self.slot("new", 201, 203), self.slot("new", 202, 205)]
        rows = sorted(self.original["enhancement_grants"]["slots"] + new, key=lambda r: r["revision"], reverse=True)
        terminal = 0; kept = []
        for row in rows:
            if row["state"] == "revoked":
                terminal += 1
                if terminal > 128: continue
            kept.append(row)
        self.after_business["enhancement_grants"].update(slots=kept, epoch=207, clock_unix_ms=205)
        for root, business, generation in ((self.before_root, self.original, 500), (self.after_root, self.after_business, 510)):
            with sqlite3.connect(core_database(root)) as db:
                db.execute("UPDATE core_state_meta SET lineage=?,generation=?", (self.lineage, generation))
                db.execute("UPDATE core_business_state SET payload=?", (json.dumps(business, separators=(",", ":")).encode(),))
            self.journal_chain(root, self.slot("old-a", 1, 2), 10)
            self.journal_chain(root, self.slot("old-b", 2, 3), 20)
        for slot in new: self.journal_chain(self.after_root, slot, 500)
        self.old_paths = []
        for name, revision in (("old-a", 1), ("old-b", 2)):
            path = self.root / (name + ".json")
            path.write_text(json.dumps(self.checkpoint(self.slot(name, revision, revision + 1))))
            self.old_paths.append(path)
        self.new_path = self.root / "new.json"
        self.new_path.write_text(json.dumps(self.checkpoint(new[0])))
        self.refresh()

    def slot(self, profile, record_revision, revision):
        h = "sha256:" + "a" * 64
        record = {"id": "record-" + profile + str(record_revision), "revision": record_revision,
                  "identity_sha256": "", "source": {"profile_id": profile, "content_sha256": h,
                  "configuration_revision": h}, "scope": {"kind": "rule", "rule": {"kind": "Domain"}},
                  "permissions": {"proxy_to_direct": False}, "origin": "explicit_review_confirm",
                  "review_sha256": h, "created_at_unix_ms": record_revision}
        record["identity_sha256"] = "sha256:" + hashlib.sha256(json.dumps(
            {"domain": "netpilot-enhancement-record-v1", "record": record}, separators=(",", ":")).encode()).hexdigest()
        return {"profile_id": profile, "scope_sha256": h + str(record_revision), "revision": revision,
                "state": "revoked", "reason": "explicit_revoke", "changed_at_unix_ms": revision, "record": record}

    def checkpoint(self, slot):
        return {"purpose": "distinct_specific_DOMAIN_DIRECT_and_real_MATCH_healthy_proxy", "run_id": "a" * 16,
                "original_profiles": {"p": {}}, "fixture_profile_id": slot["profile_id"],
                "fixture_source_name": slot["profile_id"] + ".yaml", "fixture_content_sha256": slot["record"]["source"]["content_sha256"],
                "fixture_configuration_revision": slot["record"]["source"]["configuration_revision"]}

    def journal_chain(self, root, slot, base):
        profile = slot["profile_id"]; record = slot["record"]; source = self.checkpoint(slot)
        events = [("save_profile", {"source_name": source["fixture_source_name"], "content_descriptor": {
            "content_sha256": source["fixture_content_sha256"]}}, {"profile_id": profile}, base + 1, 1),
            ("confirm_enhancement_grant", {"profile_id": profile, "review_sha256": record["review_sha256"]},
             {"record_id": record["id"], "record_sha256": record["identity_sha256"], "revision": record["revision"], "state": "active"}, base + 3, record["revision"]),
            ("revoke_enhancement_grant", {"profile_id": profile, "record_id": record["id"],
             "expected_record_revision": record["revision"], "expected_record_sha256": record["identity_sha256"]},
             {"record_id": record["id"], "record_sha256": record["identity_sha256"], "revision": slot["revision"],
              "state": "revoked", "epoch": slot["revision"] + (1 if base == 500 else 0)}, base + (6 if slot["revision"] != 205 else 8), slot["revision"]),
            ("delete_profile", {"profile_id": profile, "owner": {"summary": {"id": profile,
             "source_name": source["fixture_source_name"], "content_sha256": source["fixture_content_sha256"]}}},
             {"profile_id": profile}, base + 10, slot["revision"] + 1)]
        with sqlite3.connect(core_database(root)) as db:
            for op, payload, result, generation, clock in events:
                raw = json.dumps(payload, separators=(",", ":")).encode(); answer = json.dumps(result, separators=(",", ":")).encode()
                h = hashlib.sha256(raw).hexdigest(); token = hashlib.sha256((profile + op + str(clock)).encode()).hexdigest()[:32]
                # One profile creation/deletion may own two distinct grant records.
                logical = f"m1:{clock}:{clock + 1000}:{token}"
                if op in ("save_profile", "delete_profile"):
                    existing = db.execute("SELECT 1 FROM core_mutation_journal WHERE operation=? AND CAST(result AS TEXT)=?", (op, answer.decode())).fetchone()
                    if existing: continue
                db.execute("INSERT INTO core_mutation_journal VALUES(?,?,?,?,?,'committed',?,?,?, ?,?,?,?,?,'','',?,?, '',?)",
                           (logical, op, "sha256:" + h, h, raw, clock, clock + 1000, clock + 2000,
                            self.lineage, generation - 1, self.lineage, generation, clock,
                            answer, hashlib.sha256(answer).hexdigest(), generation))

    def pin(self, path):
        return {"path": str(path), "sha256": hashlib.sha256(path.read_bytes()).hexdigest(), "bytes": path.stat().st_size}

    def refresh(self):
        from scripts.android_upgrade_retention import _owned_raw_slots
        for side, root in (("before", self.before_root), ("after", self.after_root)):
            path = self.root / (side + ".tar")
            with tarfile.open(path, "w") as tar: tar.add(root / "no_backup", arcname="no_backup")
            projection = evidence(root, "same")
            projection["captured_unix_ms"] = 1000 if side == "before" else 2000
            projection["private_archive"] = {"sha256": self.pin(path)["sha256"], "size_bytes": path.stat().st_size}
            setattr(self, side, projection)
        with sqlite3.connect(core_database(self.before_root)) as db:
            raw, _ = _owned_raw_slots(db.execute("SELECT payload FROM core_business_state").fetchone()[0])
        old = []
        for path, (name, rev) in zip(self.old_paths, (("old-a", 1), ("old-b", 2))):
            slot = self.slot(name, rev, rev + 1); key = digest([slot["profile_id"], slot["scope_sha256"]])
            old.append({"slot_identity": key, "raw_slot_sha256": hashlib.sha256(raw[key]).hexdigest(), "checkpoint": self.pin(path)})
        proof = {"before_tar": self.pin(self.root / "before.tar"), "after_tar": self.pin(self.root / "after.tar"),
                 "new_checkpoint": self.pin(self.new_path), "old_origins": old}
        self.proof_path = self.root / "proof.json"; self.proof_path.write_text(json.dumps(proof))
        self.proof = self.pin(self.proof_path)

    def verify(self):
        return verify_runtime_retention(self.before, self.after, "same", owned_terminal_capacity_proof=self.proof)

    def change_business(self, change, side="before"):
        root = self.before_root if side == "before" else self.after_root
        with sqlite3.connect(core_database(root)) as db:
            business = json.loads(db.execute("SELECT payload FROM core_business_state").fetchone()[0])
            change(business)
            db.execute("UPDATE core_business_state SET payload=?", (json.dumps(business, separators=(",", ":")).encode(),))
        self.refresh()

    def test_explicit_original_custody_passes_while_default_stays_strict(self):
        with self.assertRaisesRegex(RetentionError, "authority identity disappeared"):
            verify_runtime_retention(self.before, self.after, "same")
        receipt = self.verify()
        self.assertEqual(2, len(receipt["covered_missing_identities"]))
        self.assertTrue(receipt["exact_original_owned_terminal_keep128_verified"])
        with self.assertRaisesRegex(RetentionError, "authority identity disappeared"):
            verify_runtime_retention(self.before, self.after, "same")

    def test_proof_pin_tamper_is_rejected(self):
        self.proof["sha256"] = "0" * 64
        with self.assertRaises(RetentionError): self.verify()

    def test_missing_delete_or_wrong_lineage_is_not_owned_custody(self):
        database = core_database(self.before_root); pristine = database.read_bytes()
        changes = [f"DELETE FROM core_mutation_journal WHERE operation='{op}'" for op in
                   ("save_profile", "confirm_enhancement_grant", "revoke_enhancement_grant", "delete_profile")]
        changes.append("UPDATE core_mutation_journal SET terminal_lineage='foreign' WHERE operation='revoke_enhancement_grant'")
        for change in changes:
            with self.subTest(change=change):
                try:
                    with sqlite3.connect(database) as db: db.execute(change)
                    self.refresh()
                    with self.assertRaises(RetentionError): self.verify()
                finally:
                    database.write_bytes(pristine)
        self.refresh()

    def test_active_or_needs_review_missing_row_cannot_qualify(self):
        for state in ("active", "needs_review"):
            with self.subTest(state=state):
                self.change_business(lambda b: b["enhancement_grants"]["slots"][1].update(state=state))
                with self.assertRaises(RetentionError): self.verify()

    def test_original_user_or_unknown_checkpoint_ownership_is_rejected(self):
        old = json.loads(self.old_paths[0].read_text()); old["original_profiles"]["old-a"] = {}
        self.old_paths[0].write_text(json.dumps(old)); self.refresh()
        with self.assertRaises(RetentionError): self.verify()
        del old["original_profiles"]["old-a"]; old["purpose"] = "unknown"
        self.old_paths[0].write_text(json.dumps(old)); self.refresh()
        with self.assertRaises(RetentionError): self.verify()

    def test_original_row_payload_or_extra_history_loss_is_rejected(self):
        self.change_business(lambda b: b["enhancement_grants"]["slots"][-1].update(reason="changed"), "after")
        with self.assertRaises(RetentionError): self.verify()

    def test_private_document_or_temporary_authority_change_is_rejected(self):
        (self.after_root / "no_backup/netpilot-rule-drafts/documents.pb").write_bytes(b"changed")
        self.refresh()
        with self.assertRaises(RetentionError): self.verify()

    def test_wrong_epoch_or_new_record_identity_is_rejected(self):
        self.change_business(lambda b: b["enhancement_grants"].update(epoch=208), "after")
        with self.assertRaises(RetentionError): self.verify()

    def test_expired_temporary_transition_cannot_hide_behind_capacity_proof(self):
        def expire(business):
            collection = business["runtime_temporary_target_routes"]
            collection.update(epoch=2, clock_unix_ms=130)
            collection["records"][0].update(state="expired", revision=2, changed_at_unix_ms=130)
        self.change_business(expire, "after")
        with self.assertRaisesRegex(RetentionError, "another configuration or authority changed"): self.verify()

    def test_current_user_revoked_slot_cannot_qualify(self):
        def add_user(business):
            business["profiles"]["old-a"] = copy.deepcopy(business["profiles"]["p"])
        for side in ("before", "after"): self.change_business(add_user, side)
        checkpoint = json.loads(self.new_path.read_text()); checkpoint["original_profiles"]["old-a"] = {}
        self.new_path.write_text(json.dumps(checkpoint)); self.refresh()
        with self.assertRaisesRegex(RetentionError, "user or unpinned old slot"): self.verify()

    def test_actual_protected_history_loss_is_rejected(self):
        with sqlite3.connect(core_database(self.after_root)) as db:
            db.execute("DELETE FROM runtime_history_observations")
        self.refresh()
        with self.assertRaises(RetentionError): self.verify()

    def test_added_record_hash_or_extra_missing_row_is_rejected(self):
        pristine = core_database(self.after_root).read_bytes()
        changes = (lambda b: b["enhancement_grants"]["slots"][0]["record"].update(identity_sha256="sha256:" + "0" * 64),
                   lambda b: b["enhancement_grants"]["slots"].pop())
        for change in changes:
            with self.subTest(change=change):
                try:
                    self.change_business(change, "after")
                    with self.assertRaises(RetentionError): self.verify()
                finally: core_database(self.after_root).write_bytes(pristine)
        self.refresh()

    def test_forged_journal_payload_hash_is_rejected(self):
        with sqlite3.connect(core_database(self.before_root)) as db:
            db.execute("UPDATE core_mutation_journal SET payload_sha256=? WHERE operation='save_profile'", ("0" * 64,))
        self.refresh()
        with self.assertRaises(RetentionError): self.verify()


class OwnedTrustedDomainSameMatchRetentionTest(unittest.TestCase):
    """New public producer purpose retains the same complete SQL custody fences."""
    def setUp(self):
        fixture = OwnedTerminalCapacityRetentionTest("test_explicit_original_custody_passes_while_default_stays_strict")
        original_slot, original_checkpoint = fixture.slot, fixture.checkpoint

        def slot(*args):
            value = original_slot(*args)
            record = value["record"]
            record["scope"]["rule"] = {"kind": "MATCH", "rule_space": "main", "binding_ordinal": 0,
                "rule_fingerprint": "sha256:" + "b" * 64, "original_adapter": "OwnedPublicRejectProxy"}
            record["permissions"] = {"proxy_to_direct": True, "direct_to_proxy": False,
                "within_original_group": False, "other_groups": [], "active_probe": False, "hedge": False}
            record["identity_sha256"] = ""
            record["identity_sha256"] = "sha256:" + hashlib.sha256(json.dumps(
                {"domain": "netpilot-enhancement-record-v1", "record": record}, separators=(",", ":")).encode()).hexdigest()
            return value

        def checkpoint(value):
            result = original_checkpoint(value)
            result.update(purpose="actual_trusted_domains_same_MATCH_single_grant",
                fixture_source_name="scoped-public-learning-" + result["run_id"] + ".yaml")
            return result

        fixture.slot, fixture.checkpoint = slot, checkpoint
        fixture.setUp()
        self.addCleanup(fixture.doCleanups)
        self.fixture = fixture

    def test_exact_purpose_complete_committed_chain_passes_with_default_still_strict(self):
        f = self.fixture
        with self.assertRaisesRegex(RetentionError, "authority identity disappeared"):
            verify_runtime_retention(f.before, f.after, "same")
        receipt = f.verify()
        self.assertEqual(2, len(receipt["covered_missing_identities"]))
        self.assertTrue(receipt["exact_original_owned_terminal_keep128_verified"])
        with self.assertRaisesRegex(RetentionError, "authority identity disappeared"):
            verify_runtime_retention(f.before, f.after, "same")

    def test_unknown_or_suffixed_purpose_cannot_admit_old_or_new_owned_origin(self):
        f = self.fixture
        for path in (f.old_paths[0], f.new_path):
            original = path.read_bytes()
            for purpose in ("unknown", "actual_trusted_domains_same_MATCH_single_grant-extra"):
                try:
                    value = json.loads(original); value["purpose"] = purpose
                    path.write_text(json.dumps(value)); f.refresh()
                    with self.subTest(checkpoint=path.name, purpose=purpose), self.assertRaises(RetentionError):
                        f.verify()
                finally:
                    path.write_bytes(original); f.refresh()

    def test_new_purpose_cannot_hide_missing_committed_chain_or_foreign_lineage(self):
        f = self.fixture; database = core_database(f.before_root); original = database.read_bytes()
        changes = ["DELETE FROM core_mutation_journal WHERE operation='" + operation + "'" for operation in
            ("save_profile", "confirm_enhancement_grant", "revoke_enhancement_grant", "delete_profile")]
        changes.append("UPDATE core_mutation_journal SET terminal_lineage='foreign' WHERE operation='confirm_enhancement_grant'")
        changes.append("UPDATE core_mutation_journal SET payload_sha256='tampered' WHERE operation='confirm_enhancement_grant'")
        for change in changes:
            try:
                with sqlite3.connect(database) as db: db.execute(change)
                f.refresh()
                with self.subTest(change=change), self.assertRaises(RetentionError):
                    f.verify()
            finally:
                database.write_bytes(original); f.refresh()


class OwnedOwnerCycleOriginTest(unittest.TestCase):
    """Bounded synthetic protobuf + original-shaped journal controls, no device."""
    def setUp(self):
        from scripts.android_upgrade_retention import _owned_snapshot
        from scripts.tests.test_scoped_authority_fair20_report import encode_message, V
        import base64
        self.protocol = V.HistoricalOwnerCycleProtocol((Path(__file__).resolve().parents[2] /
            "scripts/targetlab/descriptor_snapshots/owner-cycle-d4fd.schema.pb").read_bytes())
        self.encode = lambda name, value: base64.b64encode(encode_message(self.protocol, name, value)).decode()
        fixture = OwnedTerminalCapacityRetentionTest("test_explicit_original_custody_passes_while_default_stays_strict")
        original_slot = fixture.slot
        original_checkpoint = fixture.checkpoint
        def checkpoint(value):
            result = original_checkpoint(value)
            result["fixture_source_name"] = "scoped-public-owner-cycle-" + result["run_id"] + ".yaml"
            return result
        fixture.checkpoint = checkpoint
        def slot(*args):
            value = original_slot(*args)
            record = value["record"]
            record["schema_version"] = 1
            record["scope"]["rule"] = {"rule_space": "main", "binding_ordinal": 0,
                "rule_fingerprint": "sha256:" + "b" * 64, "kind": "Domain", "value": "owned.example.invalid",
                "original_adapter_type": "node", "original_adapter": "OwnedPublicRejectProxy",
                "original_adapter_sha256": "sha256:" + "c" * 64}
            record["permissions"] = {"within_original_group": False, "other_groups": [], "direct_to_proxy": False,
                                     "proxy_to_direct": True, "active_probe": False, "hedge": False}
            record["identity_sha256"] = ""
            record["identity_sha256"] = "sha256:" + hashlib.sha256(json.dumps(
                {"domain": "netpilot-enhancement-record-v1", "record": record}, separators=(",", ":")).encode()).hexdigest()
            return value
        fixture.slot = slot
        fixture.setUp()
        self.addCleanup(fixture.doCleanups)
        self.side = _owned_snapshot(fixture.pin(fixture.root / "before.tar"), fixture.before)
        self.slot = fixture.slot("old-a", 1, 2)
        record = self.slot["record"]
        h = "sha256:" + "a" * 64
        self.checkpoint = fixture.checkpoint(self.slot)
        self.checkpoint.update(purpose="owned_runtime_owner_generation_retirement_and_explicit_new_review_recovery",
            schema_fingerprint="sha256:d4fda0574594aeee54406b080a271a0fc9071cdd4fa4378b3edfb056f92e1c11")
        del self.checkpoint["fixture_configuration_revision"]
        version = {"lineage": fixture.lineage, "generation": 12}
        permissions = {k: v for k, v in record["permissions"].items() if k != "other_groups"}
        rule = record["scope"]["rule"]
        self.choices = {"profile_id": "old-a", "source_state_version": version, "configuration_revision": h,
            "catalog_identity_sha256": h, "kind": 2, "total_choices": 1, "next_offset": 1,
            "rules": [{k: v for k, v in rule.items() if k not in ("original_adapter_type", "original_adapter_sha256")} |
                      {"descriptor_known": True, "adapter_kind": "Http", "disposition": "route"}]}
        self.review = {"profile_id": "old-a", "review_id": "egrp1:" + "d" * 32, "review_sha256": record["review_sha256"],
            "configuration_revision": h, "collection_revision": h, "slot_revision": h,
            "scope_sha256": self.slot["scope_sha256"], "valid_until_unix_ms": 1000,
            "scope": {"rule": rule}, "permissions": permissions}
        confirm = {"profile_id": "old-a", "review_id": self.review["review_id"], "review_sha256": self.review["review_sha256"],
                   "expected_collection_revision": h, "expected_slot_revision": h}
        journal = next(row for row in self.side["journal"] if row["operation"] == "confirm_enhancement_grant" and
                       json.loads(row["result"]).get("record_id") == record["id"])
        journal["payload"] = json.dumps(confirm, separators=(",", ":")).encode()
        journal["payload_sha256"] = hashlib.sha256(journal["payload"]).hexdigest()
        journal["fingerprint"] = "sha256:" + journal["payload_sha256"]
        ref = {"logical_id": journal["logical_id"], "operation": 159, "payload_fingerprint": journal["fingerprint"],
               "created_unix_ms": journal["created_unix_ms"], "expires_unix_ms": journal["expires_unix_ms"]}
        model = copy.deepcopy(record); model["record_id"] = model.pop("id"); model["scope"].pop("kind")
        self.active = {"profile_id": "old-a", "scope_sha256": self.slot["scope_sha256"], "revision": record["revision"],
            "desired_state": "active", "reason": "explicit_review_confirm", "changed_at_unix_ms": record["created_at_unix_ms"],
            "record": model, "slot_revision": h}
        self.operations = [
            ("_fresh_choices", "read_enhancement_grant_choices", {"profile_id": "old-a", "expected_state_version": version,
                "expected_configuration_revision": h, "expected_artifact_sha256": h, "expected_owner_epoch": "original-owner",
                "kind": 2, "limit": 32}, self.choices),
            ("_new_review", "preview_enhancement_grant", {"profile_id": "old-a", "expected_state_version": version,
                "expected_configuration_revision": h, "catalog_identity_sha256": h, "permissions": permissions,
                "rule": {"binding_ordinal": 0}}, {"review": self.review}),
            ("_NEW_explicit_confirm", "confirm_enhancement_grant", confirm,
                {"mutation": {"ref": ref, "state": 3, "state_version": {"lineage": fixture.lineage,
                    "generation": journal["terminal_generation"]}, "terminal_unix_ms": journal["completed_unix_ms"]},
                 "result": {"profile_id": "old-a", "record_id": record["id"], "record_sha256": record["identity_sha256"],
                    "revision": record["revision"], "slot_revision": h, "desired_state": "active"}})]
        self.retain_wire()

    def retain_wire(self, label="N1", slot=True):
        self.checkpoint[label + "_choices_base64"] = self.encode("ReadEnhancementGrantChoicesResponse", self.choices)
        self.checkpoint[label + "_new_review_base64"] = self.encode("EnhancementGrantReview", self.review)
        self.checkpoint.pop(label + "_confirmed_slot_base64", None)
        if slot: self.checkpoint[label + "_confirmed_slot_base64"] = self.encode("EnhancementGrantSlot", self.active)
        rows = []
        for index, (suffix, op, request, answer) in enumerate(self.operations):
            common = {"protocol_version": 1, "schema_fingerprint": self.checkpoint["schema_fingerprint"], "request_id": "original-" + str(index)}
            q = {**common, "deadline_unix_ms": 1000, "execute": {op: request}}
            if index == 2: q["mutation_ref"] = answer["mutation"]["ref"]
            a = {**common, "completed_unix_ms": 1, "execute": {op: answer}}
            rows.append({"label": label + suffix, "request_base64": self.encode("RequestEnvelope", q),
                         "response_base64": self.encode("ResponseEnvelope", a)})
        self.checkpoint["exchanges"] = rows

    def verify(self):
        from scripts.android_upgrade_retention import _owned_origin
        return _owned_origin(self.side, self.checkpoint, self.slot)

    def test_N1_and_N2_original_typed_slot_and_missing_capture_digest_paths(self):
        for label in ("N1", "N2"):
            for captured in (True, False):
                with self.subTest(label=label, captured=captured):
                    self.checkpoint = {k: v for k, v in self.checkpoint.items() if not k.startswith(("N1_", "N2_"))}
                    self.retain_wire(label, captured)
                    result = self.verify()
                    self.assertEqual("original_typed_confirmed_slot_and_COMMITTED_record_digest" if captured else
                        "original_review_and_COMMITTED_record_digest_without_slot_capture", result["owner_cycle_mode"])

    def test_original_owner_cycle_versions_select_the_exact_retained_descriptor(self):
        from scripts.tests.test_scoped_authority_fair20_report import V
        repo = Path(__file__).resolve().parents[2]
        historical = repo / "scripts/targetlab/descriptor_snapshots"
        versions = [(V.Protocol, repo / "contracts/netpilot/v1/schema.pb"),
                    (V.HistoricalPreVPNContinuityProtocol, historical / "pre-vpn-continuity-224c.schema.pb"),
                    (V.HistoricalPreTCPConnectProtocol, historical / "pre-tcp-connect-ca80.schema.pb"),
                    (V.HistoricalPrePacingProtocol, historical / "pre-trial-pacing-5d3f.schema.pb"),
                    (V.HistoricalPreContextProtocol, historical / "pre-selection-context-0f26.schema.pb"),
                    (V.HistoricalPreStartupCheckProtocol, historical / "pre-startup-check-08f7.schema.pb"),
                    (V.HistoricalPreHandshakeProtocol, historical / "pre-background-handshake-f83f.schema.pb"),
                    (V.HistoricalPreRaceSkipProtocol, historical / "pre-race-skip-f9c3.schema.pb"),
                    (V.HistoricalPreDirectFamilyProtocol, historical / "pre-direct-family-c938.schema.pb"),
                    (V.HistoricalPreSelectionDetailProtocol, historical / "pre-selection-detail-d71f.schema.pb"),
                    (V.HistoricalPreMonitorBatchProtocol, historical / "pre-monitor-batch-3677.schema.pb"),
                    (V.HistoricalPreTLSRaceProtocol, historical / "pre-tls-race-a7de.schema.pb"),
                    (V.HistoricalPreLiveSelectorsProtocol, historical / "pre-live-selectors-25f7.schema.pb"),
                    (V.HistoricalPreSelectorOverridesProtocol, historical / "pre-selector-overrides-fa17.schema.pb"),
                    (V.HistoricalPreRouteSourceProtocol, historical / "pre-route-source-574d.schema.pb"),
                    (V.HistoricalPreTrustedLANSubscriptionProtocol, historical / "pre-trusted-lan-subscription-75b9.schema.pb"),
                    (V.HistoricalPreSubscriptionCheckProtocol, historical / "pre-subscription-check-ed03.schema.pb"),
                    (V.HistoricalPreProfileIntroductionProtocol, historical / "pre-profile-introduction-66d6.schema.pb"),
                    (V.HistoricalPreAddressLookupProtocol, historical / "pre-address-lookup-5adc.schema.pb"),
                    (V.HistoricalPreDraftMetadataProtocol, historical / "pre-draft-metadata-acec.schema.pb"),
                    (V.HistoricalPreReceiptProtocol, historical / "pre-receipt-8c15.schema.pb"),
                    (V.HistoricalP11Protocol, historical / "p11-3080.schema.pb"),
                    (V.HistoricalOwnerCycleProtocol, historical / "owner-cycle-d4fd.schema.pb"),
                    (V.HistoricalAuthorityProtocol, historical / "authority-ccf9.schema.pb"),
                    (V.HistoricalSixCountProtocol, historical / "six-count-d52e.schema.pb")]
        original_read = Path.read_bytes
        for reader, descriptor in versions:
            self.protocol = reader(descriptor.read_bytes())
            self.checkpoint["schema_fingerprint"] = self.protocol.fingerprint
            self.retain_wire()
            reads = []
            def retained_read(path):
                reads.append(path)
                return original_read(path)
            with self.subTest(version=reader.__name__), patch.object(Path, "read_bytes", retained_read):
                self.assertEqual("original_typed_confirmed_slot_and_COMMITTED_record_digest", self.verify()["owner_cycle_mode"])
                self.assertEqual(reads, [descriptor])
            # A declared old version never tries the current descriptor as fallback.
            with patch.object(Path, "read_bytes", lambda path: original_read(path) + b"\x00"), self.assertRaises(RetentionError):
                self.verify()

    def test_owner_cycle_checkpoint_and_each_wire_header_must_name_same_original_version(self):
        from scripts.tests.test_scoped_authority_fair20_report import V
        import base64
        original = copy.deepcopy(self.checkpoint)
        for wrong in (V.SCHEMA_SHA, V.HISTORICAL_P11_SCHEMA_SHA, V.HISTORICAL_AUTHORITY_SCHEMA_SHA, V.HISTORICAL_SIX_COUNT_SCHEMA_SHA, "0"*64):
            self.checkpoint = copy.deepcopy(original)
            self.checkpoint["schema_fingerprint"] = "sha256:" + wrong
            with self.subTest(changed="checkpoint", schema=wrong), self.assertRaises(RetentionError):
                self.verify()
        for key, kind in (("request_base64", "RequestEnvelope"), ("response_base64", "ResponseEnvelope")):
            self.checkpoint = copy.deepcopy(original)
            row = self.checkpoint["exchanges"][1]
            value = self.protocol.decode(kind, base64.b64decode(row[key]))
            value["schema_fingerprint"] = "sha256:" + V.SCHEMA_SHA
            row[key] = self.encode(kind, value)
            with self.subTest(changed=key), self.assertRaises(RetentionError):
                self.verify()

    def test_existing_corrupt_slot_never_falls_back_to_missing_capture(self):
        for value in ("", "not-base64", self.encode("EnhancementGrantSlot", {**self.active, "profile_id": "foreign"})):
            with self.subTest(value=value[:20]):
                self.checkpoint["N1_confirmed_slot_base64"] = value
                with self.assertRaises(RetentionError): self.verify()

    def test_valid_shaped_but_changed_run_id_is_not_original_provenance(self):
        self.checkpoint["run_id"] = "b" * 16
        with self.assertRaisesRegex(RetentionError, "run/source name differs"): self.verify()

    def test_source_name_must_match_complete_original_run_not_only_prefix(self):
        self.checkpoint["fixture_source_name"] = "scoped-public-owner-cycle-" + "a" * 16 + "-other.yaml"
        with self.assertRaisesRegex(RetentionError, "run/source name differs"): self.verify()

    def test_missing_oversize_duplicate_wire_and_ambiguous_review_reject(self):
        original = copy.deepcopy(self.checkpoint)
        for change in (
            lambda c: c.pop("N1_choices_base64"), lambda c: c.pop("N1_new_review_base64"),
            lambda c: c["exchanges"].pop(),
            lambda c: c.update(N1_choices_base64="A" * 87388),
            lambda c: c.update(N1_new_review_base64=c["N1_new_review_base64"] * 2),
            lambda c: c.update(N2_new_review_base64=c["N1_new_review_base64"]),
        ):
            self.checkpoint = copy.deepcopy(original); change(self.checkpoint)
            with self.subTest(change=change), self.assertRaises(RetentionError): self.verify()

    def test_configuration_source_scope_permissions_and_unknown_purpose_reject(self):
        original = copy.deepcopy(self.checkpoint)
        altered_choices = {**self.choices, "configuration_revision": "sha256:" + "f" * 64}
        altered_review = {**self.review, "permissions": {**self.review["permissions"], "hedge": True}}
        altered_slot = {**self.active, "record": {**self.active["record"], "source": {
            **self.active["record"]["source"], "configuration_revision": "sha256:" + "f" * 64}}}
        for change in (
            lambda c: c.update(fixture_configuration_revision="sha256:" + "f" * 64),
            lambda c: c.update(N1_choices_base64=self.encode("ReadEnhancementGrantChoicesResponse", altered_choices)),
            lambda c: c.update(N1_new_review_base64=self.encode("EnhancementGrantReview", altered_review)),
            lambda c: c.update(N1_confirmed_slot_base64=self.encode("EnhancementGrantSlot", altered_slot)),
            lambda c: c.update(purpose="unknown"), lambda c: c.update(schema_fingerprint="sha256:" + "0" * 64),
        ):
            self.checkpoint = copy.deepcopy(original); change(self.checkpoint)
            with self.subTest(change=change), self.assertRaises(RetentionError): self.verify()

    def test_missing_capture_still_requires_original_COMMITTED_journal_and_protects_user_active_unknown(self):
        self.retain_wire(slot=False)
        original_side, original_slot, original_cp = copy.deepcopy(self.side), copy.deepcopy(self.slot), copy.deepcopy(self.checkpoint)
        for change in (
            lambda: self.side.update(lineage="s1:" + "f" * 32),
            lambda: self.side.update(journal=[r for r in self.side["journal"] if r["operation"] != "delete_profile"]),
            lambda: self.side["journal"].remove(next(r for r in self.side["journal"] if r["operation"] == "confirm_enhancement_grant")),
            lambda: self.slot.update(state="active"), lambda: self.slot.update(state="needs_review"),
            lambda: self.checkpoint["original_profiles"].update({"old-a": {}}),
            lambda: self.slot["record"]["source"].update(configuration_revision="sha256:" + "f" * 64),
            lambda: self.slot["record"].update(identity_sha256="sha256:" + "0" * 64),
        ):
            self.side, self.slot, self.checkpoint = copy.deepcopy(original_side), copy.deepcopy(original_slot), copy.deepcopy(original_cp)
            change()
            with self.subTest(change=change), self.assertRaises(RetentionError): self.verify()


class OwnedIdentityOriginTest(unittest.TestCase):
    """Original Identity typed shape: no top-level configuration or choices copy."""
    def setUp(self):
        cycle = OwnedOwnerCycleOriginTest("test_N1_and_N2_original_typed_slot_and_missing_capture_digest_paths")
        cycle.setUp()
        self.addCleanup(cycle.doCleanups)
        from scripts.tests.test_scoped_authority_fair20_report import encode_message, V
        import base64
        self.protocol = V.Protocol((Path(__file__).resolve().parents[2] / "contracts/netpilot/v1/schema.pb").read_bytes())
        self.encode = lambda name, value: base64.b64encode(encode_message(self.protocol, name, value)).decode()
        self.side, self.slot = cycle.side, cycle.slot
        self.checkpoint = {k: v for k, v in cycle.checkpoint.items() if not k.startswith(("N1_", "N2_"))}
        self.checkpoint.update(purpose="actual_same_MATCH_learning_key_identity_isolation",
            schema_fingerprint=self.protocol.fingerprint,
            fixture_source_name="scoped-identity-" + self.checkpoint["run_id"] + ".yaml")
        record = self.slot["record"]
        rule = record["scope"]["rule"]
        rule.update(kind="MATCH", value="", original_adapter="OwnedIdentitySocks-" + self.checkpoint["run_id"])
        self.slot["scope_sha256"] = "sha256:" + hashlib.sha256(json.dumps(
            {"domain": "netpilot-enhancement-scope-v1", "scope": record["scope"]}, separators=(",", ":")).encode()).hexdigest()
        record["identity_sha256"] = ""
        record["identity_sha256"] = "sha256:" + hashlib.sha256(json.dumps(
            {"domain": "netpilot-enhancement-record-v1", "record": record}, separators=(",", ":")).encode()).hexdigest()
        self.choices = copy.deepcopy(cycle.choices)
        self.choices["rules"] = [{k: v for k, v in rule.items() if k not in ("original_adapter_type", "original_adapter_sha256")} |
            {"descriptor_known": True, "adapter_kind": "Socks5", "disposition": "route"}]
        self.review = copy.deepcopy(cycle.review)
        self.review.update(scope={"rule": rule}, scope_sha256=self.slot["scope_sha256"])
        self.active = copy.deepcopy(cycle.active)
        model = copy.deepcopy(record); model["record_id"] = model.pop("id"); model["scope"].pop("kind")
        self.active.update(record=model, scope_sha256=self.slot["scope_sha256"])
        for row in self.side["journal"]:
            if row["operation"] not in {"save_profile", "confirm_enhancement_grant", "revoke_enhancement_grant", "delete_profile"}:
                continue
            q, a = json.loads(row["payload"]), json.loads(row["result"])
            if a.get("profile_id") == self.slot["profile_id"]:
                if row["operation"] == "save_profile": q["source_name"] = self.checkpoint["fixture_source_name"]
                if row["operation"] == "delete_profile": q["owner"]["summary"]["source_name"] = self.checkpoint["fixture_source_name"]
            if a.get("record_id") == record["id"]:
                a["record_sha256"] = record["identity_sha256"]
                if row["operation"] == "revoke_enhancement_grant": q["expected_record_sha256"] = record["identity_sha256"]
            row["payload"] = json.dumps(q, separators=(",", ":")).encode()
            row["payload_sha256"] = hashlib.sha256(row["payload"]).hexdigest()
            row["fingerprint"] = "sha256:" + row["payload_sha256"]
            row["result"] = json.dumps(a, separators=(",", ":")).encode()
            row["result_sha256"] = hashlib.sha256(row["result"]).hexdigest()
        self.operations = copy.deepcopy(cycle.operations)
        self.operations[0] = ("identity_MATCH_fresh_choices", self.operations[0][1], self.operations[0][2], self.choices)
        self.operations[1] = ("identity_MATCH_preview", self.operations[1][1], self.operations[1][2], {"review": self.review})
        self.operations[2] = ("identity_ONLY_MATCH_confirm", self.operations[2][1], self.operations[2][2], self.operations[2][3])
        self.source = {"profile_id": self.slot["profile_id"], "artifact_sha256": "sha256:" + "a" * 64,
                       "owner_epoch": "rm1:" + "e" * 32 + ":1"}
        self.operations[0][2]["expected_owner_epoch"] = self.source["owner_epoch"]
        self.operations[2][3]["result"]["record_sha256"] = record["identity_sha256"]
        self.retain_wire()

    def retain_wire(self, conflict=False):
        self.checkpoint.update(MATCH_rule_base64=self.encode("EnhancementGrantRuleChoice", self.choices["rules"][0]),
            MATCH_review_base64=self.encode("EnhancementGrantReview", self.review),
            MATCH_slot_base64=self.encode("EnhancementGrantSlot", self.active),
            source_base64=self.encode("RouteAuthoritySource", self.source))
        rows = []
        for i, (label, op, payload, answer) in enumerate(self.operations):
            common = {"protocol_version": 1, "schema_fingerprint": self.protocol.fingerprint, "request_id": "identity-original-" + str(i)}
            q = {**common, "deadline_unix_ms": 1000, "execute": {op: payload}}
            if i == 2: q["mutation_ref"] = answer["mutation"]["ref"]
            a = {**common, "completed_unix_ms": i + 5, "execute": {op: answer}}
            rows.append({"label": label, "request_base64": self.encode("RequestEnvelope", q),
                         "response_base64": self.encode("ResponseEnvelope", a)})
        if conflict:
            q = self.protocol.decode("RequestEnvelope", __import__("base64").b64decode(rows[0]["request_base64"]))
            q["request_id"] = "identity-original-conflict"
            q["execute"]["read_enhancement_grant_choices"]["expected_state_version"]["generation"] -= 1
            a = {"protocol_version": 1, "schema_fingerprint": self.protocol.fingerprint,
                 "request_id": q["request_id"], "completed_unix_ms": 4, "error": {"code": 3, "origin": 2}}
            rows.insert(0, {"label": rows[0]["label"], "request_base64": self.encode("RequestEnvelope", q),
                            "response_base64": self.encode("ResponseEnvelope", a)})
        self.checkpoint["exchanges"] = rows

    def verify(self):
        from scripts.android_upgrade_retention import _owned_origin
        return _owned_origin(self.side, self.checkpoint, self.slot)

    def change_wire(self, index, side, change):
        import base64
        key, kind = ("request_base64", "RequestEnvelope") if side == "request" else ("response_base64", "ResponseEnvelope")
        row = self.checkpoint["exchanges"][index]
        value = self.protocol.decode(kind, base64.b64decode(row[key])); change(value); row[key] = self.encode(kind, value)

    def test_original_identity_shape_and_bounded_Core_conflict_prefix_pass(self):
        for conflict in (False, True):
            self.retain_wire(conflict)
            with self.subTest(conflict=conflict):
                self.assertNotIn("fixture_configuration_revision", self.checkpoint)
                self.assertEqual("original_identity_MATCH_review_slot_and_COMMITTED_record_digest", self.verify()["identity_mode"])

    def test_identity_current_and_retained_historical_versions_never_borrow_headers(self):
        from scripts.tests.test_scoped_authority_fair20_report import V
        repo = Path(__file__).resolve().parents[2]
        historical = repo / "scripts/targetlab/descriptor_snapshots"
        versions = [(V.Protocol, repo / "contracts/netpilot/v1/schema.pb"),
                    (V.HistoricalPreVPNContinuityProtocol, historical / "pre-vpn-continuity-224c.schema.pb"),
                    (V.HistoricalPreTCPConnectProtocol, historical / "pre-tcp-connect-ca80.schema.pb"),
                    (V.HistoricalPrePacingProtocol, historical / "pre-trial-pacing-5d3f.schema.pb"),
                    (V.HistoricalPreContextProtocol, historical / "pre-selection-context-0f26.schema.pb"),
                    (V.HistoricalPreStartupCheckProtocol, historical / "pre-startup-check-08f7.schema.pb"),
                    (V.HistoricalPreHandshakeProtocol, historical / "pre-background-handshake-f83f.schema.pb"),
                    (V.HistoricalPreRaceSkipProtocol, historical / "pre-race-skip-f9c3.schema.pb"),
                    (V.HistoricalPreDirectFamilyProtocol, historical / "pre-direct-family-c938.schema.pb"),
                    (V.HistoricalPreSelectionDetailProtocol, historical / "pre-selection-detail-d71f.schema.pb"),
                    (V.HistoricalPreMonitorBatchProtocol, historical / "pre-monitor-batch-3677.schema.pb"),
                    (V.HistoricalPreTLSRaceProtocol, historical / "pre-tls-race-a7de.schema.pb"),
                    (V.HistoricalPreLiveSelectorsProtocol, historical / "pre-live-selectors-25f7.schema.pb"),
                    (V.HistoricalPreSelectorOverridesProtocol, historical / "pre-selector-overrides-fa17.schema.pb"),
                    (V.HistoricalPreRouteSourceProtocol, historical / "pre-route-source-574d.schema.pb"),
                    (V.HistoricalPreTrustedLANSubscriptionProtocol, historical / "pre-trusted-lan-subscription-75b9.schema.pb"),
                    (V.HistoricalPreSubscriptionCheckProtocol, historical / "pre-subscription-check-ed03.schema.pb"),
                    (V.HistoricalPreProfileIntroductionProtocol, historical / "pre-profile-introduction-66d6.schema.pb"),
                    (V.HistoricalPreAddressLookupProtocol, historical / "pre-address-lookup-5adc.schema.pb"),
                    (V.HistoricalPreDraftMetadataProtocol, historical / "pre-draft-metadata-acec.schema.pb"),
                    (V.HistoricalPreReceiptProtocol, historical / "pre-receipt-8c15.schema.pb"),
                    (V.HistoricalP11Protocol, historical / "p11-3080.schema.pb"),
                    (V.HistoricalOwnerCycleProtocol, historical / "owner-cycle-d4fd.schema.pb"),
                    (V.HistoricalAuthorityProtocol, historical / "authority-ccf9.schema.pb"),
                    (V.HistoricalSixCountProtocol, historical / "six-count-d52e.schema.pb")]
        for reader, descriptor in versions:
            self.protocol = reader(descriptor.read_bytes())
            self.checkpoint["schema_fingerprint"] = self.protocol.fingerprint
            self.retain_wire()
            with self.subTest(version=reader.__name__):
                self.assertEqual("original_identity_MATCH_review_slot_and_COMMITTED_record_digest", self.verify()["identity_mode"])
            original = copy.deepcopy(self.checkpoint)
            for other, _ in versions:
                if other is reader:
                    continue
                self.checkpoint = copy.deepcopy(original)
                self.checkpoint["schema_fingerprint"] = "sha256:" + other.SCHEMA_SHA
                with self.subTest(consumer=other.__name__, producer=reader.__name__), self.assertRaises(RetentionError):
                    self.verify()
            self.checkpoint = original

    def test_identity_run_source_schema_and_configuration_are_independent(self):
        original = copy.deepcopy(self.checkpoint)
        changed = {**self.review, "configuration_revision": "sha256:" + "f" * 64}
        for change in (lambda c: c.update(run_id="b" * 16),
                       lambda c: c.update(fixture_source_name=c["fixture_source_name"] + ".extra"),
                       lambda c: c.update(schema_fingerprint="sha256:" + "0" * 64),
                       lambda c: c.update(purpose="unknown"),
                       lambda c: c.update(fixture_configuration_revision="sha256:" + "f" * 64),
                       lambda c: c.update(MATCH_review_base64=self.encode("EnhancementGrantReview", changed))):
            self.checkpoint = copy.deepcopy(original); change(self.checkpoint)
            with self.subTest(change=change), self.assertRaises(RetentionError): self.verify()

    def test_identity_missing_bad_or_foreign_slot_never_uses_SQL_or_top_config(self):
        original = copy.deepcopy(self.checkpoint)
        for change in (lambda c: c.pop("MATCH_slot_base64"), lambda c: c.update(MATCH_slot_base64=""),
                       lambda c: c.update(MATCH_slot_base64="bad-base64"),
                       lambda c: c.update(MATCH_slot_base64=self.encode("EnhancementGrantSlot", {**self.active, "profile_id": "foreign"}))):
            self.checkpoint = copy.deepcopy(original); self.checkpoint["fixture_configuration_revision"] = self.review["configuration_revision"]; change(self.checkpoint)
            with self.subTest(change=change), self.assertRaises(RetentionError): self.verify()

    def test_identity_complete_MATCH_and_runtime_source_cannot_be_substituted(self):
        original = copy.deepcopy(self.checkpoint)
        for change in (lambda c: c.pop("MATCH_rule_base64"),
                       lambda c: c.update(MATCH_rule_base64=self.encode("EnhancementGrantRuleChoice", {**self.choices["rules"][0], "adapter_kind": "Http"})),
                       lambda c: c.update(source_base64=self.encode("RouteAuthoritySource", {**self.source, "owner_epoch": "foreign"}))):
            self.checkpoint = copy.deepcopy(original); change(self.checkpoint)
            with self.subTest(change=change), self.assertRaises(RetentionError): self.verify()

    def test_identity_Confirm_must_be_original_COMMITTED_record_and_journal(self):
        side, cp, slot = copy.deepcopy(self.side), copy.deepcopy(self.checkpoint), copy.deepcopy(self.slot)
        for change in (lambda: self.change_wire(2, "response", lambda a: a["execute"]["confirm_enhancement_grant"]["mutation"].update(state=2)),
                       lambda: self.change_wire(2, "response", lambda a: a["execute"]["confirm_enhancement_grant"]["result"].update(record_sha256="sha256:" + "0" * 64)),
                       lambda: self.side["journal"].remove(next(r for r in self.side["journal"] if r["operation"] == "confirm_enhancement_grant")),
                       lambda: self.slot.update(state="active"),
                       lambda: self.slot["record"].update(identity_sha256="sha256:" + "0" * 64)):
            self.side, self.checkpoint, self.slot = copy.deepcopy(side), copy.deepcopy(cp), copy.deepcopy(slot); change()
            with self.subTest(change=change), self.assertRaises(RetentionError): self.verify()

    def test_identity_conflicts_cannot_hide_duplicate_success_mutation_or_changed_source(self):
        self.retain_wire(True); original = copy.deepcopy(self.checkpoint)
        for change in (lambda: self.checkpoint["exchanges"].insert(1, copy.deepcopy(self.checkpoint["exchanges"][1])),
                       lambda: self.change_wire(0, "response", lambda a: a["error"].update(origin=3)),
                       lambda: self.change_wire(0, "request", lambda q: q.update(mutation_ref=self.operations[2][3]["mutation"]["ref"])),
                       lambda: self.change_wire(0, "request", lambda q: q["execute"]["read_enhancement_grant_choices"].update(expected_owner_epoch="foreign")),
                       lambda: self.change_wire(0, "request", lambda q: q["execute"]["read_enhancement_grant_choices"]["expected_state_version"].update(generation=99)),
                       lambda: self.change_wire(0, "request", lambda q: q.update(deadline_unix_ms=999)),
                       lambda: self.change_wire(0, "request", lambda q: q.update(deadline_unix_ms=5000))):
            self.checkpoint = copy.deepcopy(original); change()
            with self.subTest(change=change), self.assertRaises(RetentionError): self.verify()


if __name__ == "__main__":
    unittest.main()
