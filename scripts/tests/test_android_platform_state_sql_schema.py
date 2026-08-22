from __future__ import annotations

import sqlite3
import hashlib
import subprocess
import tempfile
import unittest
from pathlib import Path


ROOT = Path(__file__).resolve().parents[2]
SCHEMA = (
    ROOT
    / "ui/flutter/android/app/src/main/assets/android-platform-state-v1.sql"
)
NATIVE_RUNTIME_SCHEMA = (
    ROOT
    / "ui/flutter/android/app/src/main/assets/android-platform-state-v2-native-runtime.sql"
)
HOST_GC_SCHEMA = ROOT / "ui/flutter/android/app/src/main/assets/android-platform-state-v12-host-gc.sql"

class AndroidPlatformStateSqlSchemaTest(unittest.TestCase):
    def setUp(self) -> None:
        self.temporary = tempfile.TemporaryDirectory()
        self.database = Path(self.temporary.name) / "platform-state.db"
        completed = self.execute(SCHEMA.read_text(encoding="utf-8"))
        self.assertEqual(0, completed.returncode, completed.stderr)

    def tearDown(self) -> None:
        self.temporary.cleanup()

    def query(self, sql: str) -> list[str]:
        try:
            with sqlite3.connect(self.database) as connection:
                rows = connection.execute(sql).fetchall()
        except sqlite3.Error as error:
            self.fail(f"SQLite query failed: {error}")
        return [
            "|".join("" if value is None else str(value) for value in row)
            for row in rows
        ]

    def execute(self, sql: str) -> subprocess.CompletedProcess[str]:
        try:
            with sqlite3.connect(self.database) as connection:
                connection.executescript("PRAGMA foreign_keys=ON;\n" + sql)
        except sqlite3.Error as error:
            return subprocess.CompletedProcess(
                args=["python-sqlite3", str(self.database)],
                returncode=1,
                stdout="",
                stderr=str(error),
            )
        return subprocess.CompletedProcess(
            args=["python-sqlite3", str(self.database)],
            returncode=0,
            stdout="",
            stderr="",
        )

    def assert_sql_rejected(self, sql: str, message: str) -> None:
        rejected = self.execute(sql)
        self.assertNotEqual(0, rejected.returncode)
        self.assertIn(message, rejected.stderr)

    def install_native_runtime_schema(self) -> None:
        completed = self.execute(NATIVE_RUNTIME_SCHEMA.read_text(encoding="utf-8"))
        self.assertEqual(0, completed.returncode, completed.stderr)

    def install_host_gc_schema(self) -> None:
        completed = self.execute(HOST_GC_SCHEMA.read_text(encoding="utf-8"))
        self.assertEqual(0, completed.returncode, completed.stderr)

    def insert_gc_bound_fixture(self, db, generation: int, payload: bytes = b"{}") -> None:
        # SQL bounds fixture only; not a real Authority transaction witness.
        db.execute(
            "INSERT INTO host_history_gc_witnesses(format_version,recorded_unix_ms,"
            "retain_until_unix_ms,host_lineage_sha256,predecessor_generation,candidate_generation,"
            "payload_bytes,payload_sha256,payload) VALUES(1,1000,604801000,?,?,?,?,?,?)",
            ("a" * 64, generation, generation + 1, len(payload),
             hashlib.sha256(payload).hexdigest(), payload),
        )

    def test_host_gc_asset_is_additive_and_keeps_every_original_sql_object(self) -> None:
        self.install_native_runtime_schema()
        with sqlite3.connect(self.database) as db:
            before = dict(db.execute("SELECT name,sql FROM sqlite_master WHERE sql IS NOT NULL"))
            rows = {name: db.execute('SELECT * FROM "' + name + '"').fetchall()
                    for (name,) in db.execute("SELECT name FROM sqlite_master WHERE type='table'")}
        self.install_host_gc_schema()
        with sqlite3.connect(self.database) as db:
            after = dict(db.execute("SELECT name,sql FROM sqlite_master WHERE sql IS NOT NULL"))
            self.assertEqual({name: after[name] for name in before}, before)
            for name, original in rows.items():
                self.assertEqual(db.execute('SELECT * FROM "' + name + '"').fetchall(), original)
            self.assertEqual(db.execute("PRAGMA integrity_check").fetchone(), ("ok",))
            self.assertEqual(db.execute("PRAGMA foreign_key_check").fetchall(), [])
            self.assertIn("host_history_gc_witnesses", after)

    def test_host_gc_rows_are_immutable_and_declared_window_cannot_change(self) -> None:
        self.install_host_gc_schema()
        with sqlite3.connect(self.database) as db:
            self.insert_gc_bound_fixture(db, 1)
            original = db.execute("SELECT * FROM host_history_gc_witnesses").fetchone()
            with self.assertRaisesRegex(sqlite3.IntegrityError, "immutable"):
                db.execute("UPDATE host_history_gc_witnesses SET recorded_unix_ms=1001")
            self.assertEqual(db.execute("SELECT * FROM host_history_gc_witnesses").fetchone(), original)
            with self.assertRaises(sqlite3.IntegrityError):
                db.execute("INSERT INTO host_history_gc_witnesses VALUES(2,1,1000,1001,?,2,3,2,?,?)",
                           ("a" * 64, hashlib.sha256(b"{}").hexdigest(), b"{}"))

    def test_host_gc_event_count_is_bounded_by_real_sql_trigger(self) -> None:
        self.install_host_gc_schema()
        with sqlite3.connect(self.database) as db:
            for generation in range(1, 4097):
                self.insert_gc_bound_fixture(db, generation)
            with self.assertRaisesRegex(sqlite3.IntegrityError, "capacity"):
                self.insert_gc_bound_fixture(db, 4097)
            self.assertEqual(db.execute("SELECT count(*) FROM host_history_gc_witnesses").fetchone(), (4096,))

    def test_host_gc_byte_limit_is_bounded_by_real_sql_trigger(self) -> None:
        self.install_host_gc_schema()
        with sqlite3.connect(self.database) as db:
            payload = b"x" * 1048576
            for generation in range(1, 9):
                self.insert_gc_bound_fixture(db, generation, payload)
            with self.assertRaisesRegex(sqlite3.IntegrityError, "capacity"):
                self.insert_gc_bound_fixture(db, 9)
            self.assertEqual(db.execute("SELECT sum(payload_bytes) FROM host_history_gc_witnesses").fetchone(), (8388608,))

    def test_internal_restore_operation_binds_command_effect_and_manifest(self) -> None:
        now = 1_700_000_000_000
        expires = now + 60_000
        logical_id = f"m1:{now}:{expires}:{'9' * 32}"
        operation = "INTERNAL_RESTORE_NATIVE_RUNTIME"
        fingerprint = "sha256:" + "9" * 64
        effect_id = "e1:" + "9" * 32
        inserted = self.execute(
            "INSERT INTO host_commands("
            "logical_id,operation,payload_fingerprint,canonical_payload,phase,state,"
            "created_unix_ms,updated_unix_ms,expires_unix_ms) VALUES("
            f"'{logical_id}','{operation}','{fingerprint}','{{}}','dispatched','running',"
            f"{now},{now},{expires});"
            "INSERT INTO host_command_effects("
            "effect_id,command_logical_id,command_ordinal,command_operation,"
            "command_payload_fingerprint,command_created_unix_ms,command_expires_unix_ms,"
            "kind,state,attempt,created_unix_ms,updated_unix_ms) VALUES("
            f"'{effect_id}','{logical_id}',1,'{operation}','{fingerprint}',{now},{expires},"
            f"'start_native_tunnel','ready',0,{now},{now});"
            "INSERT INTO host_command_effect_manifests("
            "command_logical_id,command_operation,command_payload_fingerprint,"
            "command_created_unix_ms,command_expires_unix_ms,effect_count,last_ordinal) VALUES("
            f"'{logical_id}','{operation}','{fingerprint}',{now},{expires},1,1);"
        )
        self.assertEqual(0, inserted.returncode, inserted.stderr)
        self.assertEqual(
            [f"{operation}|{operation}|1|1"],
            self.query(
                "SELECT command.operation || '|' || effect.command_operation || '|' || "
                "manifest.effect_count || '|' || manifest.last_ordinal "
                "FROM host_commands AS command "
                "JOIN host_command_effects AS effect "
                "ON effect.command_logical_id=command.logical_id "
                "JOIN host_command_effect_manifests AS manifest "
                "ON manifest.command_logical_id=command.logical_id"
            ),
        )

    def test_retired_resources_checkpoint_is_the_only_same_epoch_detach_path(self) -> None:
        self.install_native_runtime_schema()
        now = 1_700_000_000_000
        epoch = "pe1:" + "a" * 64
        setup = self.execute(
            "INSERT INTO platform_meta(singleton,schema_version,host_lineage,"
            "host_generation,dedupe_floor_unix_ms) VALUES("
            "1,1,'h1:0123456789abcdef0123456789abcdef',1,0);"
            "INSERT INTO native_runtime_state("
            "singleton,process_epoch,process_started_unix_ms,service_generation,lifecycle,"
            "resource_revision,updated_unix_ms,external_witness_id,detail) VALUES("
            f"1,'{epoch}',{now},NULL,'detached',2,{now},'runtime:detached',NULL);"
            "UPDATE native_runtime_state SET service_generation=1,lifecycle='attached',"
            f"resource_revision=4,updated_unix_ms={now + 1},"
            "external_witness_id='runtime:attached' WHERE singleton=1;"
            "UPDATE native_runtime_state SET lifecycle='retired',resource_revision=6,"
            f"updated_unix_ms={now + 2},external_witness_id='runtime:retired',"
            "detail='physical cleanup pending' WHERE singleton=1;"
        )
        self.assertEqual(0, setup.returncode, setup.stderr)

        invalid_updates = (
            (
                "UPDATE native_runtime_state SET lifecycle='attached',service_generation=2,"
                "resource_revision=8,detail=NULL WHERE singleton=1;",
                "retired service cannot attach a successor",
            ),
            (
                "UPDATE native_runtime_state SET lifecycle='detached',service_generation=NULL,"
                "resource_revision=10,detail=NULL WHERE singleton=1;",
                "retired checkpoint cannot skip the exact +2 revision",
            ),
            (
                "UPDATE native_runtime_state SET lifecycle='detached',service_generation=NULL,"
                "resource_revision=8,detail=NULL,process_started_unix_ms="
                f"{now + 1} WHERE singleton=1;",
                "retired checkpoint cannot change process identity",
            ),
            (
                "UPDATE native_runtime_state SET lifecycle='detached',resource_revision=8,"
                "detail=NULL WHERE singleton=1;",
                "detached checkpoint cannot retain service generation",
            ),
            (
                "UPDATE native_runtime_state SET lifecycle='detached',service_generation=NULL,"
                "resource_revision=8 WHERE singleton=1;",
                "detached checkpoint cannot retain retirement detail",
            ),
        )
        for sql, reason in invalid_updates:
            with self.subTest(reason=reason):
                self.assert_sql_rejected(sql, "native runtime state transition is invalid")

        detached = self.execute(
            "UPDATE native_runtime_state SET lifecycle='detached',service_generation=NULL,"
            f"resource_revision=8,updated_unix_ms={now + 3},"
            "external_witness_id='runtime:resources-abandoned',detail=NULL WHERE singleton=1;"
        )
        self.assertEqual(0, detached.returncode, detached.stderr)
        self.assertEqual(
            [f"{epoch}|detached|8|none|none"],
            self.query(
                "SELECT process_epoch || '|' || lifecycle || '|' || resource_revision || '|' || "
                "COALESCE(service_generation, 'none') || '|' || COALESCE(detail, 'none') "
                "FROM native_runtime_state"
            ),
        )

        attached = self.execute(
            "UPDATE native_runtime_state SET lifecycle='attached',service_generation=2,"
            f"resource_revision=10,updated_unix_ms={now + 4},"
            "external_witness_id='runtime:attached-2' WHERE singleton=1;"
        )
        self.assertEqual(0, attached.returncode, attached.stderr)
        self.assert_sql_rejected(
            "UPDATE native_runtime_state SET lifecycle='detached',service_generation=NULL,"
            "resource_revision=12 WHERE singleton=1;",
            "native runtime state transition is invalid",
        )

    def test_normalized_inventory_foreign_keys_and_query_order(self) -> None:
        self.assertEqual(
            [
                "artifact_lifecycle_references",
                "artifact_lifecycle_state",
                "corrupt_tunnel_snapshot",
                "host_command_effect_manifests",
                "host_command_effects",
                "host_commands",
                "host_history_cardinality",
                "host_lifecycle_ownership",
                "platform_meta",
                "platform_preferences",
                "routing_policy_handoff",
                "tunnel_artifacts",
                "tunnel_session",
                "vpn_permission_requests",
            ],
            self.query(
                "SELECT name FROM sqlite_master "
                "WHERE type='table' ORDER BY name"
            ),
        )

    def test_routing_policy_handoff_is_one_way_and_fully_witnessed(self) -> None:
        lineage = "h1:" + "1" * 32
        core_lineage = "s1:" + "2" * 32
        logical_id = "m1:1700000000000:1700000060000:" + "3" * 32
        witness = "sha256:" + "4" * 64
        seeded = self.execute(
            "INSERT INTO platform_meta(singleton,schema_version,host_lineage,host_generation," 
            "dedupe_floor_unix_ms,effect_history_floor_unix_ms) "
            f"VALUES(1,1,'{lineage}',7,1,1);"
            "INSERT INTO platform_preferences(singleton,language_tag,smart_routing,generation) "
            "VALUES(1,'zh',1,5);"
            "INSERT INTO routing_policy_handoff(singleton,state,legacy_smart_routing," 
            "legacy_preferences_generation,legacy_host_lineage,legacy_host_generation) "
            f"VALUES(1,'legacy',1,5,'{lineage}',7);"
        )
        self.assertEqual(0, seeded.returncode, seeded.stderr)
        self.assert_sql_rejected(
            "UPDATE routing_policy_handoff SET state='complete';",
            "CHECK constraint failed",
        )
        pending = self.execute(
            "UPDATE routing_policy_handoff SET state='core_committed_host_pending',"
            f"core_mutation_logical_id='{logical_id}',core_state_lineage='{core_lineage}',"
            f"core_state_generation=9,adoption_witness_sha256='{witness}' WHERE singleton=1;"
        )
        self.assertEqual(0, pending.returncode, pending.stderr)
        complete = self.execute(
            "UPDATE routing_policy_handoff SET state='complete' WHERE singleton=1;"
        )
        self.assertEqual(0, complete.returncode, complete.stderr)
        self.assertEqual(
            [f"complete|1|5|{lineage}|7|{logical_id}|{core_lineage}|9|{witness}"],
            self.query(
                "SELECT state || '|' || legacy_smart_routing || '|' || "
                "legacy_preferences_generation || '|' || legacy_host_lineage || '|' || "
                "legacy_host_generation || '|' || core_mutation_logical_id || '|' || "
                "core_state_lineage || '|' || core_state_generation || '|' || "
                "adoption_witness_sha256 FROM routing_policy_handoff"
            ),
        )
        self.assertEqual(
            ["dedupe_floor_unix_ms|none", "effect_history_floor_unix_ms|0"],
            self.query(
                "SELECT name || '|' || COALESCE(dflt_value, 'none') "
                "FROM pragma_table_info('platform_meta') "
                "WHERE name IN ('dedupe_floor_unix_ms','effect_history_floor_unix_ms') "
                "ORDER BY cid"
            ),
        )
        self.assertEqual(
            [
                "host_command_effects_history_floor_insert_guard",
                "host_command_effects_history_floor_update_guard",
                "host_commands_history_floor_insert_guard",
                "host_commands_history_floor_update_guard",
                "platform_meta_history_floor_insert_guard",
                "platform_meta_history_floor_update_guard",
            ],
            self.query(
                "SELECT name FROM sqlite_master WHERE type='trigger' "
                "AND name LIKE '%history_floor%' ORDER BY name"
            ),
        )

    def test_host_history_cardinality_is_seeded_constant_time_and_transactional(self) -> None:
        self.assertEqual(
            ["1|0|0|0|0"],
            self.query(
                "SELECT singleton || '|' || command_count || '|' || effect_count || '|' || "
                "mutation_revision || '|' || sealed_revision "
                "FROM host_history_cardinality"
            ),
        )
        self.assertEqual(
            [
                "host_command_effects_cardinality_delete",
                "host_command_effects_cardinality_insert",
                "host_commands_cardinality_delete",
                "host_commands_cardinality_insert",
            ],
            self.query(
                "SELECT name FROM sqlite_master WHERE type='trigger' "
                "AND name LIKE '%_cardinality_%' ORDER BY name"
            ),
        )
        trigger_sql = " ".join(
            self.query(
                "SELECT lower(sql) FROM sqlite_master WHERE type='trigger' "
                "AND name IN ('host_commands_capacity','host_command_effects_capacity') "
                "ORDER BY name"
            )
        )
        self.assertNotIn("count(*)", trigger_sql)
        self.assertIn("host_history_cardinality", trigger_sql)
        self.assertIn("singleton = 1", trigger_sql)
        self.assertEqual(
            [
                "host_command_effect_manifests_mutation_delete",
                "host_command_effect_manifests_mutation_insert",
                "host_command_effect_manifests_mutation_update",
                "host_command_effects_mutation_update",
                "host_commands_mutation_update",
                "host_lifecycle_ownership_mutation_delete",
                "host_lifecycle_ownership_mutation_insert",
                "host_lifecycle_ownership_mutation_update",
            ],
            self.query(
                "SELECT name FROM sqlite_master WHERE type='trigger' "
                "AND name LIKE '%_mutation_%' ORDER BY name"
            ),
        )
        self.assert_sql_rejected(
            "UPDATE host_history_cardinality SET command_count=0.5 WHERE singleton=1;",
            "CHECK constraint failed",
        )

        now = 1_700_000_000_000
        expires = now + 60_000
        logical_id = "cardinality-command"
        operation = "OPERATION_UPDATE_UI_PREFERENCES"
        fingerprint = "sha256:" + "c" * 64
        command = (
            "INSERT INTO host_commands("
            "logical_id,operation,payload_fingerprint,canonical_payload,phase,state,"
            "created_unix_ms,updated_unix_ms,expires_unix_ms) VALUES("
            f"'{logical_id}','{operation}','{fingerprint}','{{}}','dispatched','running',"
            f"{now},{now},{expires});"
        )
        effect = (
            "INSERT INTO host_command_effects("
            "effect_id,command_logical_id,command_ordinal,command_operation,"
            "command_payload_fingerprint,command_created_unix_ms,command_expires_unix_ms,"
            "kind,state,attempt,created_unix_ms,updated_unix_ms) VALUES("
            f"'e1:{'c' * 32}','{logical_id}',1,'{operation}','{fingerprint}',{now},{expires},"
            f"'publish_notification','ready',0,{now},{now});"
        )
        inserted = self.execute(command + effect)
        self.assertEqual(0, inserted.returncode, inserted.stderr)
        self.assertEqual(
            ["1|1|1|1|2|0"],
            self.query(
                "SELECT command_count || '|' || effect_count || '|' || "
                "(SELECT count(*) FROM host_commands) || '|' || "
                "(SELECT count(*) FROM host_command_effects) || '|' || mutation_revision || '|' || "
                "sealed_revision FROM host_history_cardinality"
            ),
        )

        rolled_back = self.execute(
            "BEGIN;"
            + command.replace(logical_id, "rolled-back-command").replace(
                fingerprint, "sha256:" + "d" * 64
            )
            + "ROLLBACK;"
        )
        self.assertEqual(0, rolled_back.returncode, rolled_back.stderr)
        self.assertEqual(["1|1|2|0"], self.query(
            "SELECT command_count || '|' || effect_count || '|' || mutation_revision || '|' || "
            "sealed_revision FROM host_history_cardinality"
        ))

        deleted = self.execute(f"DELETE FROM host_commands WHERE logical_id='{logical_id}';")
        self.assertEqual(0, deleted.returncode, deleted.stderr)
        self.assertEqual(
            ["0|0|0|0|4|0"],
            self.query(
                "SELECT command_count || '|' || effect_count || '|' || "
                "(SELECT count(*) FROM host_commands) || '|' || "
                "(SELECT count(*) FROM host_command_effects) || '|' || mutation_revision || '|' || "
                "sealed_revision FROM host_history_cardinality"
            ),
        )
        self.assert_sql_rejected(
            "BEGIN;DELETE FROM host_history_cardinality WHERE singleton=1;" + command + "ROLLBACK;",
            "host command capacity exceeded",
        )
        self.assertEqual(
            ["1|0|0|4|0"],
            self.query(
                "SELECT singleton || '|' || command_count || '|' || effect_count || '|' || "
                "mutation_revision || '|' || sealed_revision "
                "FROM host_history_cardinality"
            ),
        )
        index_sql = "\n".join(
            self.query(
                "SELECT sql FROM sqlite_master "
                "WHERE name='host_commands_created_index'"
            )
        )
        self.assertIn("created_unix_ms DESC, logical_id ASC", index_sql)

        self.assertEqual(
            [
                "operation|0",
                "phase|0",
                "state|0",
                "target_token|0",
                "target_generation|0",
                "target_revision|0",
                "target_updated_unix_ms|0",
            ],
            self.query(
                "SELECT name || '|' || desc FROM "
                "pragma_index_xinfo('host_commands_permission_owner_index') "
                "WHERE key=1 ORDER BY seqno"
            ),
        )
        self.assertEqual(
            [
                "content_sha256|content_size_bytes",
                "lifecycle_singleton|lifecycle_epoch",
            ],
            self.query(
                "SELECT group_concat(\"from\", '|') FROM "
                "pragma_foreign_key_list('artifact_lifecycle_references') "
                "GROUP BY id ORDER BY group_concat(\"from\", '|')"
            ),
        )
        self.assertEqual(
            [
                "0:command_logical_id->logical_id:RESTRICT:CASCADE",
                "1:command_operation->operation:RESTRICT:CASCADE",
                "2:command_payload_fingerprint->payload_fingerprint:RESTRICT:CASCADE",
                "3:command_created_unix_ms->created_unix_ms:RESTRICT:CASCADE",
                "4:command_expires_unix_ms->expires_unix_ms:RESTRICT:CASCADE",
            ],
            self.query(
                "SELECT seq || ':' || \"from\" || '->' || \"to\" || ':' || "
                "on_update || ':' || on_delete "
                "FROM pragma_foreign_key_list('host_command_effects') "
                "WHERE \"table\"='host_commands' ORDER BY seq"
            ),
        )

    def test_host_history_cardinality_rejects_replace_identity_conflicts(self) -> None:
        now = 1_700_000_000_000
        expires = now + 60_000
        operation = "OPERATION_UPDATE_UI_PREFERENCES"
        command_a = "replace-command-a"
        command_b = "replace-command-b"
        fingerprint_a = "sha256:" + "a" * 64
        fingerprint_b = "sha256:" + "b" * 64
        effect_a = "e1:" + "a" * 32
        effect_b = "e1:" + "b" * 32

        def command(logical_id: str, fingerprint: str) -> str:
            return (
                "INSERT INTO host_commands("
                "logical_id,operation,payload_fingerprint,canonical_payload,phase,state,"
                "created_unix_ms,updated_unix_ms,expires_unix_ms) VALUES("
                f"'{logical_id}','{operation}','{fingerprint}','{{}}','dispatched','running',"
                f"{now},{now},{expires});"
            )

        def effect(effect_id: str, logical_id: str, fingerprint: str) -> str:
            return (
                "INSERT INTO host_command_effects("
                "effect_id,command_logical_id,command_ordinal,command_operation,"
                "command_payload_fingerprint,command_created_unix_ms,command_expires_unix_ms,"
                "kind,state,attempt,created_unix_ms,updated_unix_ms) VALUES("
                f"'{effect_id}','{logical_id}',1,'{operation}','{fingerprint}',{now},{expires},"
                f"'publish_notification','ready',0,{now},{now});"
            )

        inserted = self.execute(
            command(command_a, fingerprint_a)
            + command(command_b, fingerprint_b)
            + effect(effect_a, command_a, fingerprint_a)
            + effect(effect_b, command_b, fingerprint_b)
        )
        self.assertEqual(0, inserted.returncode, inserted.stderr)

        self.assert_sql_rejected(
            command(command_a, fingerprint_a).replace("INSERT INTO", "INSERT OR REPLACE INTO", 1),
            "host command identity already exists",
        )
        cross_identity_effect = effect(effect_a, command_b, fingerprint_b).replace(
            "INSERT INTO", "INSERT OR REPLACE INTO", 1
        )
        self.assert_sql_rejected(
            cross_identity_effect,
            "host command effect identity or open slot already exists",
        )
        partial_open_effect = effect("e1:" + "c" * 32, command_a, fingerprint_a).replace(
            ",1,'OPERATION_UPDATE_UI_PREFERENCES'",
            ",2,'OPERATION_UPDATE_UI_PREFERENCES'",
            1,
        )
        self.assert_sql_rejected(
            partial_open_effect.replace("INSERT INTO", "INSERT OR REPLACE INTO", 1),
            "host command effect identity or open slot already exists",
        )
        self.assert_sql_rejected(
            "UPDATE OR REPLACE host_commands SET logical_id='replace-command-b' "
            "WHERE logical_id='replace-command-a';",
            "host command identity is immutable",
        )
        self.assert_sql_rejected(
            "UPDATE OR REPLACE host_command_effects SET "
            f"command_logical_id='{command_b}',command_payload_fingerprint='{fingerprint_b}' "
            f"WHERE effect_id='{effect_a}';",
            "host command effect identity is immutable or open slot is occupied",
        )
        self.assertEqual(
            ["2|2|2|2"],
            self.query(
                "SELECT command_count || '|' || effect_count || '|' || "
                "(SELECT count(*) FROM host_commands) || '|' || "
                "(SELECT count(*) FROM host_command_effects) FROM host_history_cardinality"
            ),
        )
        self.assertEqual(
            [command_a, command_b],
            self.query("SELECT logical_id FROM host_commands ORDER BY logical_id"),
        )
        self.assertEqual(
            [
                f"{effect_a}|{command_a}|1",
                f"{effect_b}|{command_b}|1",
            ],
            self.query(
                "SELECT effect_id || '|' || command_logical_id || '|' || command_ordinal "
                "FROM host_command_effects ORDER BY effect_id"
            ),
        )

    def test_effect_history_binds_full_command_and_limits_one_open_effect(self) -> None:
        now = 1_700_000_000_000
        expires = now + 60_000
        logical_id = f"m1:{now}:{expires}:0123456789abcdef0123456789abcdef"
        operation = "OPERATION_UPDATE_UI_PREFERENCES"
        fingerprint = "sha256:" + "a" * 64
        command = (
            "INSERT INTO host_commands("
            "logical_id,operation,payload_fingerprint,canonical_payload,phase,state,"
            "created_unix_ms,updated_unix_ms,expires_unix_ms) VALUES("
            f"'{logical_id}','{operation}','{fingerprint}','{{}}','dispatched','running',"
            f"{now},{now},{expires});"
        )
        terminal = (
            "INSERT INTO host_command_effects("
            "effect_id,command_logical_id,command_ordinal,command_operation,"
            "command_payload_fingerprint,command_created_unix_ms,command_expires_unix_ms,"
            "kind,state,attempt,lease_owner,lease_until_unix_ms,created_unix_ms,"
            "updated_unix_ms,terminal_unix_ms,last_proof_id,last_proof_outcome,"
            "last_proof_observed_unix_ms,last_proof_claim_fingerprint,"
            "last_proof_external_witness) VALUES("
            f"'e1:{'1' * 32}','{logical_id}',1,'{operation}','{fingerprint}',{now},{expires},"
            f"'publish_notification','succeeded',1,'worker-1',{now + 10_000},{now},"
            f"{now + 1},{now + 1},'p1:{'1' * 32}','succeeded',{now + 1},"
            f"'sha256:{'f' * 64}','notification:1');"
        )
        ready = (
            "INSERT INTO host_command_effects("
            "effect_id,command_logical_id,command_ordinal,command_operation,"
            "command_payload_fingerprint,command_created_unix_ms,command_expires_unix_ms,"
            "kind,state,attempt,created_unix_ms,updated_unix_ms) VALUES("
            f"'e1:{'2' * 32}','{logical_id}',2,'{operation}','{fingerprint}',{now},{expires},"
            f"'publish_notification','ready',0,{now + 2},{now + 2});"
        )
        completed = self.execute(command + terminal + ready)
        self.assertEqual(0, completed.returncode, completed.stderr)
        self.assertEqual(
            ["1|succeeded", "2|ready"],
            self.query(
                "SELECT command_ordinal || '|' || state FROM host_command_effects "
                "ORDER BY command_ordinal"
            ),
        )

        second_open = ready.replace(f"'e1:{'2' * 32}'", f"'e1:{'3' * 32}'").replace(
            f"'{logical_id}',2,", f"'{logical_id}',3,"
        )
        rejected = self.execute(second_open)
        self.assertNotEqual(0, rejected.returncode)
        self.assertIn("host command effect identity or open slot already exists", rejected.stderr)

    def test_history_floors_are_monotonic_atomic_and_delete_complete_timestamp_buckets(self) -> None:
        now = 1_700_000_000_000
        expires = now + 60_000
        operation = "OPERATION_UPDATE_UI_PREFERENCES"
        commands = []
        for index, created in ((1, now), (2, now), (3, now + 1), (4, now + 1)):
            logical_id = f"history-{index}"
            fingerprint = "sha256:" + format(index, "x") * 64
            phase = "settled" if index <= 2 else "dispatched"
            state = "committed" if index <= 2 else "running"
            terminal = f",{created + 1}" if index <= 2 else ",NULL"
            commands.append(
                "INSERT INTO host_commands("
                "logical_id,operation,payload_fingerprint,canonical_payload,phase,state,"
                "created_unix_ms,updated_unix_ms,expires_unix_ms,terminal_unix_ms) VALUES("
                f"'{logical_id}','{operation}','{fingerprint}','{{}}','{phase}','{state}',"
                f"{created},{created + (1 if index <= 2 else 0)},{expires + index}{terminal});"
            )
        setup = self.execute(
            "INSERT INTO platform_meta(singleton,schema_version,host_lineage,host_generation,"
            "dedupe_floor_unix_ms,effect_history_floor_unix_ms) VALUES("
            "1,1,'h1:0123456789abcdef0123456789abcdef',1,0,0);"
            + "".join(commands)
            + "INSERT INTO host_command_effects("
            "effect_id,command_logical_id,command_ordinal,command_operation,"
            "command_payload_fingerprint,command_created_unix_ms,command_expires_unix_ms,"
            "kind,state,attempt,created_unix_ms,updated_unix_ms) VALUES("
            f"'e1:{'3' * 32}','history-3',1,'{operation}','sha256:{'3' * 64}',"
            f"{now + 1},{expires + 3},'publish_notification','ready',0,{now + 2},{now + 2});"
            + "INSERT INTO host_command_effects("
            "effect_id,command_logical_id,command_ordinal,command_operation,"
            "command_payload_fingerprint,command_created_unix_ms,command_expires_unix_ms,"
            "kind,state,attempt,created_unix_ms,updated_unix_ms) VALUES("
            f"'e1:{'4' * 32}','history-4',1,'{operation}','sha256:{'4' * 64}',"
            f"{now + 1},{expires + 4},'publish_notification','ready',0,{now + 2},{now + 2});"
        )
        self.assertEqual(0, setup.returncode, setup.stderr)

        partial_command_bucket = self.execute(
            "BEGIN;"
            "DELETE FROM host_commands WHERE logical_id='history-1';"
            f"UPDATE platform_meta SET dedupe_floor_unix_ms={now} WHERE singleton=1;"
            "ROLLBACK;"
        )
        self.assertNotEqual(0, partial_command_bucket.returncode)
        self.assertIn("durable history floor is invalid", partial_command_bucket.stderr)
        self.assertEqual(
            ["4|2|0|0"],
            self.query(
                "SELECT count(*) || '|' || "
                f"sum(created_unix_ms={now}) || '|' || dedupe_floor_unix_ms || '|' || "
                "effect_history_floor_unix_ms FROM host_commands, platform_meta"
            ),
        )
        maintenance_only_command_floor = self.execute(
            "BEGIN;"
            f"DELETE FROM host_commands WHERE created_unix_ms={now};"
            f"UPDATE platform_meta SET dedupe_floor_unix_ms={now} WHERE singleton=1;"
            "ROLLBACK;"
        )
        self.assertNotEqual(0, maintenance_only_command_floor.returncode)
        self.assertIn("durable history floor is invalid", maintenance_only_command_floor.stderr)
        self.assertEqual(["1|4"], self.query(
            "SELECT host_generation || '|' || count(*) FROM platform_meta, host_commands"
        ))

        compacted_commands = self.execute(
            "BEGIN;"
            f"DELETE FROM host_commands WHERE created_unix_ms={now};"
            f"UPDATE platform_meta SET dedupe_floor_unix_ms={now},host_generation=2 "
            "WHERE singleton=1 AND host_generation=1;"
            "COMMIT;"
        )
        self.assertEqual(0, compacted_commands.returncode, compacted_commands.stderr)
        self.assertEqual([f"2|{now}|0"], self.query(
            "SELECT count(*) || '|' || dedupe_floor_unix_ms || '|' || "
            "effect_history_floor_unix_ms FROM host_commands, platform_meta"
        ))
        self.assert_sql_rejected(
            f"UPDATE platform_meta SET dedupe_floor_unix_ms={now - 1} WHERE singleton=1;",
            "durable history floor is invalid",
        )
        self.assert_sql_rejected(
            "INSERT INTO host_commands(logical_id,operation,payload_fingerprint,canonical_payload,"
            "phase,state,created_unix_ms,updated_unix_ms,expires_unix_ms) VALUES("
            f"'revived','{operation}','sha256:{'9' * 64}','{{}}','dispatched','running',"
            f"{now},{now},{expires + 9});",
            "host command is at or below the durable history floor",
        )
        self.assert_sql_rejected(
            f"UPDATE host_commands SET created_unix_ms={now} WHERE logical_id='history-3';",
            "host command is at or below the durable history floor",
        )

        partial_effect_bucket = self.execute(
            "BEGIN;"
            f"DELETE FROM host_command_effects WHERE effect_id='e1:{'3' * 32}';"
            f"UPDATE platform_meta SET effect_history_floor_unix_ms={now + 2} WHERE singleton=1;"
            "ROLLBACK;"
        )
        self.assertNotEqual(0, partial_effect_bucket.returncode)
        self.assertIn("durable history floor is invalid", partial_effect_bucket.stderr)
        self.assertEqual(["2|0"], self.query(
            "SELECT count(*) || '|' || effect_history_floor_unix_ms "
            "FROM host_command_effects, platform_meta"
        ))
        maintenance_only_effect_floor = self.execute(
            "BEGIN;DELETE FROM host_command_effects;"
            f"UPDATE platform_meta SET effect_history_floor_unix_ms={now + 2} WHERE singleton=1;"
            "ROLLBACK;"
        )
        self.assertNotEqual(0, maintenance_only_effect_floor.returncode)
        self.assertIn("durable history floor is invalid", maintenance_only_effect_floor.stderr)

        compacted_effects = self.execute(
            "BEGIN;DELETE FROM host_command_effects;"
            f"UPDATE platform_meta SET effect_history_floor_unix_ms={now + 2},host_generation=3 "
            "WHERE singleton=1 AND host_generation=2;COMMIT;"
        )
        self.assertEqual(0, compacted_effects.returncode, compacted_effects.stderr)
        self.assert_sql_rejected(
            "INSERT INTO host_command_effects("
            "effect_id,command_logical_id,command_ordinal,command_operation,"
            "command_payload_fingerprint,command_created_unix_ms,command_expires_unix_ms,"
            "kind,state,attempt,created_unix_ms,updated_unix_ms) VALUES("
            f"'e1:{'5' * 32}','history-3',2,'{operation}','sha256:{'3' * 64}',"
            f"{now + 1},{expires + 3},'publish_notification','ready',0,{now + 2},{now + 2});",
            "host command effect is at or below the durable history floor",
        )
        inserted_above_effect_floor = self.execute(
            "INSERT INTO host_command_effects("
            "effect_id,command_logical_id,command_ordinal,command_operation,"
            "command_payload_fingerprint,command_created_unix_ms,command_expires_unix_ms,"
            "kind,state,attempt,created_unix_ms,updated_unix_ms) VALUES("
            f"'e1:{'6' * 32}','history-3',2,'{operation}','sha256:{'3' * 64}',"
            f"{now + 1},{expires + 3},'publish_notification','ready',0,{now + 3},{now + 3});"
        )
        self.assertEqual(0, inserted_above_effect_floor.returncode, inserted_above_effect_floor.stderr)
        self.assert_sql_rejected(
            "UPDATE host_command_effects "
            f"SET created_unix_ms={now + 2} WHERE effect_id='e1:{'6' * 32}';",
            "host command effect is at or below the durable history floor",
        )

    def test_effect_manifest_distinguishes_valid_empty_history_and_binds_full_command(self) -> None:
        now = 1_700_000_000_000
        expires = now + 60_000
        logical_id = f"m1:{now}:{expires}:0123456789abcdef0123456789abcdef"
        operation = "OPERATION_UPDATE_UI_PREFERENCES"
        fingerprint = "sha256:" + "a" * 64
        command = (
            "INSERT INTO host_commands("
            "logical_id,operation,payload_fingerprint,canonical_payload,phase,state,"
            "created_unix_ms,updated_unix_ms,expires_unix_ms) VALUES("
            f"'{logical_id}','{operation}','{fingerprint}','{{}}','preparing','running',"
            f"{now},{now},{expires});"
        )
        completed = self.execute(command)
        self.assertEqual(0, completed.returncode, completed.stderr)

        self.assert_sql_rejected(
            "INSERT INTO host_command_effect_manifests("
            "command_logical_id,command_operation,command_payload_fingerprint,"
            "command_created_unix_ms,command_expires_unix_ms,effect_count,last_ordinal) VALUES("
            f"'{logical_id}','OPERATION_STOP_TUNNEL','{fingerprint}',{now},{expires},0,0);",
            "FOREIGN KEY constraint failed",
        )
        completed = self.execute(
            "INSERT INTO host_command_effect_manifests("
            "command_logical_id,command_operation,command_payload_fingerprint,"
            "command_created_unix_ms,command_expires_unix_ms,effect_count,last_ordinal) VALUES("
            f"'{logical_id}','{operation}','{fingerprint}',{now},{expires},0,0);"
        )
        self.assertEqual(0, completed.returncode, completed.stderr)
        self.assertEqual(
            [f"{logical_id}|0|0|0"],
            self.query(
                "SELECT command_logical_id || '|' || effect_count || '|' || last_ordinal || '|' || "
                "(SELECT count(*) FROM host_command_effects) "
                "FROM host_command_effect_manifests"
            ),
        )
        self.assert_sql_rejected(
            "UPDATE host_command_effect_manifests SET effect_count=1,last_ordinal=0 "
            f"WHERE command_logical_id='{logical_id}';",
            "CHECK constraint failed",
        )
        completed = self.execute(
            f"DELETE FROM host_commands WHERE logical_id='{logical_id}';"
        )
        self.assertEqual(0, completed.returncode, completed.stderr)
        self.assertEqual(
            ["0"],
            self.query("SELECT count(*) FROM host_command_effect_manifests"),
        )

    def test_artifact_update_is_rejected_and_original_blob_survives(self) -> None:
        sha256 = "a" * 64
        insert = self.execute(
            "INSERT INTO tunnel_artifacts(sha256,size_bytes,config) "
            f"VALUES('{sha256}',1,X'78'); "
            f"UPDATE tunnel_artifacts SET config=X'79' WHERE sha256='{sha256}';"
        )
        self.assertNotEqual(0, insert.returncode)
        self.assertIn("immutable", insert.stderr)
        self.assertEqual(["78"], self.query("SELECT hex(config) FROM tunnel_artifacts"))

    def test_artifact_size_is_bounded_before_android_blob_materialization(self) -> None:
        oversized = self.execute(
            "INSERT INTO tunnel_artifacts(sha256,size_bytes,config) "
            f"VALUES('{'b' * 64}',4194305,zeroblob(4194305));"
        )
        self.assertNotEqual(0, oversized.returncode)
        self.assertIn("CHECK constraint failed", oversized.stderr)

    def test_session_can_pin_distinct_artifacts_at_the_same_core_version(self) -> None:
        now = 1_700_000_000_000
        desired = "c" * 64
        applied = "d" * 64
        lineage = "s1:0123456789abcdef0123456789abcdef"
        sql = (
            "INSERT INTO platform_meta(singleton,schema_version,host_lineage,"
            "host_generation,dedupe_floor_unix_ms) VALUES("
            "1,1,'h1:0123456789abcdef0123456789abcdef',1,0);"
            "INSERT INTO tunnel_artifacts(sha256,size_bytes,config) "
            f"VALUES('{desired}',1,X'63'),('{applied}',1,X'64');"
            "INSERT INTO tunnel_session("
            "singleton,phase,token,generation,revision,desired_artifact_sha256,"
            "applied_artifact_sha256,config_core_lineage,config_core_generation,"
            "profile_id,smart_routing,clash_port,updated_unix_ms,runtime_apply_state,"
            "runtime_target_lineage,runtime_target_generation,runtime_applied_lineage,"
            "runtime_applied_generation,runtime_error,runtime_recovery_required) VALUES("
            f"1,'active','{'e' * 64}',1,2,'{desired}','{applied}','{lineage}',2,"
            f"'profile-1',1,39100,{now},'pending','{lineage}',2,'{lineage}',2,'',0);"
        )
        completed = self.execute(sql)
        self.assertEqual(0, completed.returncode, completed.stderr)
        self.assertEqual(
            [f"{desired}|{applied}|2"],
            self.query(
                "SELECT desired_artifact_sha256 || '|' || applied_artifact_sha256 || '|' || "
                "(SELECT count(*) FROM tunnel_artifacts) FROM tunnel_session"
            ),
        )
        self.assert_sql_rejected(
            "UPDATE tunnel_session SET runtime_applied_generation=3 WHERE singleton=1;",
            "CHECK constraint failed",
        )
        self.assertEqual(
            ["2"],
            self.query("SELECT runtime_applied_generation FROM tunnel_session"),
        )
        failed = self.execute(
            "UPDATE tunnel_session SET runtime_apply_state='failed',"
            "runtime_error='reload failed' WHERE singleton=1;"
        )
        self.assertEqual(0, failed.returncode, failed.stderr)
        self.assertEqual(
            ["failed|2|reload failed"],
            self.query(
                "SELECT runtime_apply_state || '|' || runtime_applied_generation || '|' || "
                "runtime_error FROM tunnel_session"
            ),
        )
        self.assert_sql_rejected(
            "UPDATE tunnel_session SET runtime_applied_generation=3 WHERE singleton=1;",
            "CHECK constraint failed",
        )

    def test_artifact_lifecycle_snapshot_is_bounded_epoch_fenced_and_meta_owned(self) -> None:
        setup = (
            "INSERT INTO platform_meta(singleton,schema_version,host_lineage,"
            "host_generation,dedupe_floor_unix_ms) VALUES("
            "1,1,'h1:0123456789abcdef0123456789abcdef',1,0);"
            "INSERT INTO artifact_lifecycle_state(singleton,snapshot,epoch) "
            "VALUES(1,X'01',1);"
        )
        completed = self.execute(setup)
        self.assertEqual(0, completed.returncode, completed.stderr)
        self.assertEqual(
            ["blob|1|1"],
            self.query(
                "SELECT typeof(snapshot) || '|' || length(snapshot) || '|' || epoch "
                "FROM artifact_lifecycle_state"
            ),
        )

        self.assert_sql_rejected(
            "UPDATE artifact_lifecycle_state SET snapshot=zeroblob(262145);",
            "CHECK constraint failed",
        )
        self.assert_sql_rejected(
            "UPDATE artifact_lifecycle_state SET epoch=0;",
            "CHECK constraint failed",
        )
        completed = self.execute("DELETE FROM platform_meta WHERE singleton=1;")
        self.assertEqual(0, completed.returncode, completed.stderr)
        self.assertEqual(
            ["0"],
            self.query("SELECT count(*) FROM artifact_lifecycle_state"),
        )
        self.assert_sql_rejected(
            "INSERT INTO artifact_lifecycle_state(singleton,snapshot,epoch) VALUES(1,X'01',1);",
            "FOREIGN KEY constraint failed",
        )

    def test_lifecycle_descriptor_reference_is_an_exact_gc_pin(self) -> None:
        content = "a" * 64
        lineage = "s1:0123456789abcdef0123456789abcdef"
        setup = (
            "INSERT INTO platform_meta(singleton,schema_version,host_lineage,"
            "host_generation,dedupe_floor_unix_ms) VALUES("
            "1,1,'h1:0123456789abcdef0123456789abcdef',1,0);"
            "INSERT INTO tunnel_artifacts(sha256,size_bytes,config) "
            f"VALUES('{content}',1,X'61');"
            "INSERT INTO artifact_lifecycle_state(singleton,snapshot,epoch) "
            "VALUES(1,X'01',1);"
            "INSERT INTO artifact_lifecycle_references("
            "lifecycle_singleton,lifecycle_epoch,content_sha256,content_size_bytes,"
            "source_lineage,source_generation,smart_routing) VALUES("
            f"1,1,'{content}',1,'{lineage}',7,1);"
        )
        completed = self.execute(setup)
        self.assertEqual(0, completed.returncode, completed.stderr)

        self.assert_sql_rejected(
            f"DELETE FROM tunnel_artifacts WHERE sha256='{content}';",
            "FOREIGN KEY constraint failed",
        )
        self.assert_sql_rejected(
            "INSERT INTO artifact_lifecycle_references("
            "lifecycle_singleton,lifecycle_epoch,content_sha256,content_size_bytes,"
            "source_lineage,source_generation,smart_routing) VALUES("
            f"1,1,'{content}',2,'{lineage}',8,0);",
            "FOREIGN KEY constraint failed",
        )
        completed = self.execute(
            "UPDATE artifact_lifecycle_state SET epoch=2 WHERE singleton=1;"
        )
        self.assertEqual(0, completed.returncode, completed.stderr)
        self.assertEqual(
            [f"2|{content}|1|{lineage}|7|1"],
            self.query(
                "SELECT lifecycle_epoch || '|' || content_sha256 || '|' || "
                "content_size_bytes || '|' || source_lineage || '|' || "
                "source_generation || '|' || smart_routing "
                "FROM artifact_lifecycle_references"
            ),
        )

        completed = self.execute(
            "DELETE FROM artifact_lifecycle_state WHERE singleton=1;"
            f"DELETE FROM tunnel_artifacts WHERE sha256='{content}';"
        )
        self.assertEqual(0, completed.returncode, completed.stderr)
        self.assertEqual(
            ["0|0"],
            self.query(
                "SELECT (SELECT count(*) FROM artifact_lifecycle_references) || '|' || "
                "(SELECT count(*) FROM tunnel_artifacts)"
            ),
        )

    def test_lifecycle_reference_capacity_is_exactly_512_descriptors(self) -> None:
        content = "b" * 64
        lineage = "s1:0123456789abcdef0123456789abcdef"
        setup = (
            "INSERT INTO platform_meta(singleton,schema_version,host_lineage,"
            "host_generation,dedupe_floor_unix_ms) VALUES("
            "1,1,'h1:0123456789abcdef0123456789abcdef',1,0);"
            "INSERT INTO tunnel_artifacts(sha256,size_bytes,config) "
            f"VALUES('{content}',1,X'62');"
            "INSERT INTO artifact_lifecycle_state(singleton,snapshot,epoch) "
            "VALUES(1,X'01',1);"
        )
        references = "".join(
            "INSERT INTO artifact_lifecycle_references("
            "lifecycle_singleton,lifecycle_epoch,content_sha256,content_size_bytes,"
            "source_lineage,source_generation,smart_routing) VALUES("
            f"1,1,'{content}',1,'{lineage}',{generation},{generation % 2});"
            for generation in range(1, 513)
        )
        completed = self.execute(setup + references)
        self.assertEqual(0, completed.returncode, completed.stderr)
        self.assertEqual(
            ["512"],
            self.query("SELECT count(*) FROM artifact_lifecycle_references"),
        )
        self.assert_sql_rejected(
            "INSERT INTO artifact_lifecycle_references("
            "lifecycle_singleton,lifecycle_epoch,content_sha256,content_size_bytes,"
            "source_lineage,source_generation,smart_routing) VALUES("
            f"1,1,'{content}',1,'{lineage}',513,1);",
            "artifact lifecycle reference capacity exceeded",
        )

    def test_host_lifecycle_ownership_is_all_or_none_and_foreign_key_bound(self) -> None:
        now = 1_700_000_000_000
        expires = now + 60_000
        owner_id = f"m1:{now}:{expires}:{'1' * 32}"
        stop_id = f"m1:{now + 1}:{expires + 1}:{'2' * 32}"
        owner_fingerprint = "sha256:" + "a" * 64
        stop_fingerprint = "sha256:" + "b" * 64
        effect_id = "e1:" + "3" * 32
        cleanup_token = "c" * 64
        setup = (
            "INSERT INTO platform_meta(singleton,schema_version,host_lineage,"
            "host_generation,dedupe_floor_unix_ms) VALUES("
            "1,1,'h1:0123456789abcdef0123456789abcdef',1,0);"
            "INSERT INTO host_commands(logical_id,operation,payload_fingerprint,"
            "canonical_payload,phase,state,created_unix_ms,updated_unix_ms,expires_unix_ms) VALUES("
            f"'{owner_id}','OPERATION_START_TUNNEL','{owner_fingerprint}','{{}}',"
            f"'dispatched','running',{now},{now},{expires});"
            "INSERT INTO host_commands(logical_id,operation,payload_fingerprint,"
            "canonical_payload,phase,state,created_unix_ms,updated_unix_ms,expires_unix_ms,"
            "target_token,target_generation,target_revision,target_updated_unix_ms) VALUES("
            f"'{stop_id}','OPERATION_STOP_TUNNEL','{stop_fingerprint}','{{}}',"
            f"'waiting_external','reserved',{now + 1},{now + 1},{expires + 1},"
            f"'{cleanup_token}',1,2,{now});"
            "INSERT INTO host_command_effects(effect_id,command_logical_id,command_ordinal,"
            "command_operation,command_payload_fingerprint,command_created_unix_ms,"
            "command_expires_unix_ms,kind,state,attempt,lease_owner,lease_until_unix_ms,"
            "created_unix_ms,updated_unix_ms) VALUES("
            f"'{effect_id}','{owner_id}',1,'OPERATION_START_TUNNEL','{owner_fingerprint}',"
            f"{now},{expires},'start_native_tunnel','claimed',1,'worker-1',{now + 10_000},"
            f"{now},{now});"
        )
        completed = self.execute(setup)
        self.assertEqual(0, completed.returncode, completed.stderr)

        self.assert_sql_rejected(
            "INSERT INTO host_lifecycle_ownership("
            "singleton,execution_owner_logical_id,reserved_stop_logical_id) VALUES("
            f"1,'{owner_id}','{stop_id}');",
            "CHECK constraint failed",
        )
        self.assert_sql_rejected(
            "INSERT INTO host_lifecycle_ownership("
            "singleton,execution_owner_logical_id,reserved_stop_logical_id,"
            "blocking_owner_logical_id,blocking_effect_id,cleanup_token,cleanup_generation,"
            "cleanup_revision,cleanup_updated_unix_ms,wait_reason) VALUES("
            f"1,'{owner_id}','{stop_id}','{owner_id}','e1:{'9' * 32}',"
            f"'{cleanup_token}',1,2,{now},'active_native_claim');",
            "FOREIGN KEY constraint failed",
        )
        completed = self.execute(
            "INSERT INTO host_lifecycle_ownership("
            "singleton,execution_owner_logical_id,reserved_stop_logical_id,"
            "blocking_owner_logical_id,blocking_effect_id,cleanup_token,cleanup_generation,"
            "cleanup_revision,cleanup_updated_unix_ms,wait_reason) VALUES("
            f"1,'{owner_id}','{stop_id}','{owner_id}','{effect_id}',"
            f"'{cleanup_token}',1,2,{now},'active_native_claim');"
        )
        self.assertEqual(0, completed.returncode, completed.stderr)
        self.assertEqual(
            [f"{owner_id}|{stop_id}|{effect_id}|2|active_native_claim"],
            self.query(
                "SELECT execution_owner_logical_id || '|' || reserved_stop_logical_id || '|' || "
                "blocking_effect_id || '|' || cleanup_revision || '|' || wait_reason "
                "FROM host_lifecycle_ownership"
            ),
        )
        self.assert_sql_rejected(
            f"DELETE FROM host_commands WHERE logical_id='{owner_id}';",
            "FOREIGN KEY constraint failed",
        )

    def test_effect_and_proof_descriptor_cursor_and_detail_presence_are_distinct(self) -> None:
        now = 1_700_000_000_000
        lineage = "s1:0123456789abcdef0123456789abcdef"
        artifact = "d" * 64
        cleanup_token = "e" * 64
        rows: list[tuple[str, str, str, str, int, int]] = []
        for index, operation in enumerate(
            (
                "OPERATION_START_TUNNEL",
                "OPERATION_STOP_TUNNEL",
                "OPERATION_UPDATE_UI_PREFERENCES",
            ),
            start=1,
        ):
            created = now + index
            expires = created + 60_000
            logical_id = f"m1:{created}:{expires}:{str(index) * 32}"
            fingerprint = "sha256:" + format(index, "x") * 64
            rows.append((logical_id, operation, fingerprint, str(index), created, expires))

        commands = "".join(
            "INSERT INTO host_commands(logical_id,operation,payload_fingerprint,"
            "canonical_payload,phase,state,created_unix_ms,updated_unix_ms,expires_unix_ms) VALUES("
            f"'{logical_id}','{operation}','{fingerprint}','{{}}','dispatched','running',"
            f"{created},{created},{expires});"
            for logical_id, operation, fingerprint, _, created, expires in rows
        )
        first = rows[0]
        second = rows[1]
        third = rows[2]
        desired_effect = (
            "INSERT INTO host_command_effects("
            "effect_id,command_logical_id,command_ordinal,command_operation,"
            "command_payload_fingerprint,command_created_unix_ms,command_expires_unix_ms,"
            "kind,state,attempt,lease_owner,lease_until_unix_ms,"
            "desired_artifact_sha256,desired_artifact_size_bytes,"
            "desired_artifact_source_lineage,desired_artifact_source_generation,"
            "desired_artifact_smart_routing,created_unix_ms,updated_unix_ms,terminal_unix_ms,"
            "last_proof_id,last_proof_outcome,last_proof_observed_unix_ms,"
            "last_proof_claim_fingerprint,last_proof_external_witness,"
            "last_proof_desired_artifact_sha256,last_proof_desired_artifact_size_bytes,"
            "last_proof_desired_artifact_source_lineage,"
            "last_proof_desired_artifact_source_generation,"
            "last_proof_desired_artifact_smart_routing) VALUES("
            f"'e1:{'1' * 32}','{first[0]}',1,'{first[1]}','{first[2]}',{first[4]},{first[5]},"
            f"'prepare_start_artifact','succeeded',1,'worker-1',{first[4] + 10_000},"
            f"'{artifact}',7,'{lineage}',3,1,{first[4]},{first[4] + 1},{first[4] + 1},"
            f"'p1:{'1' * 32}','succeeded',{first[4] + 1},'sha256:{'f' * 64}',"
            f"'core-artifact:1','{artifact}',7,'{lineage}',3,1);"
        )
        cleanup_effect = (
            "INSERT INTO host_command_effects("
            "effect_id,command_logical_id,command_ordinal,command_operation,"
            "command_payload_fingerprint,command_created_unix_ms,command_expires_unix_ms,"
            "kind,state,attempt,lease_owner,lease_until_unix_ms,cleanup_token,cleanup_generation,"
            "cleanup_revision,cleanup_updated_unix_ms,created_unix_ms,updated_unix_ms,"
            "terminal_unix_ms,last_proof_id,last_proof_outcome,last_proof_observed_unix_ms,"
            "last_proof_claim_fingerprint,last_proof_external_witness,last_proof_cleanup_token,"
            "last_proof_cleanup_generation,last_proof_cleanup_revision,"
            "last_proof_cleanup_updated_unix_ms) VALUES("
            f"'e1:{'2' * 32}','{second[0]}',1,'{second[1]}','{second[2]}',"
            f"{second[4]},{second[5]},'cleanup_superseded_tunnel','succeeded',1,'worker-2',"
            f"{second[4] + 10_000},'{cleanup_token}',1,2,{second[4]},"
            f"{second[4]},{second[4] + 1},{second[4] + 1},'p1:{'2' * 32}','succeeded',"
            f"{second[4] + 1},'sha256:{'e' * 64}','native-cleanup:2','{cleanup_token}',1,2,"
            f"{second[4]});"
        )
        failed_effect = (
            "INSERT INTO host_command_effects("
            "effect_id,command_logical_id,command_ordinal,command_operation,"
            "command_payload_fingerprint,command_created_unix_ms,command_expires_unix_ms,"
            "kind,state,attempt,lease_owner,lease_until_unix_ms,created_unix_ms,updated_unix_ms,"
            "terminal_unix_ms,detail,last_proof_id,last_proof_outcome,"
            "last_proof_observed_unix_ms,last_proof_claim_fingerprint,"
            "last_proof_external_witness,last_proof_detail) VALUES("
            f"'e1:{'3' * 32}','{third[0]}',1,'{third[1]}','{third[2]}',{third[4]},{third[5]},"
            f"'publish_notification','failed_terminal',1,'worker-3',{third[4] + 10_000},"
            f"{third[4]},{third[4] + 1},{third[4] + 1},'notification failed',"
            f"'p1:{'3' * 32}','failed_terminal',{third[4] + 1},'sha256:{'d' * 64}',"
            "'notification:3','notification failed');"
        )
        completed = self.execute(commands + desired_effect + cleanup_effect + failed_effect)
        self.assertEqual(0, completed.returncode, completed.stderr)
        self.assertEqual(
            [
                "7:1|artifact:7:1|none|none",
                "none|none|cursor:2|none",
                "none|none|none|notification failed",
            ],
            self.query(
                "SELECT COALESCE(desired_artifact_size_bytes || ':' || "
                "desired_artifact_smart_routing, 'none') || '|' || "
                "CASE WHEN last_proof_desired_artifact_sha256 IS NULL THEN 'none' ELSE "
                "'artifact:' || last_proof_desired_artifact_size_bytes || ':' || "
                "last_proof_desired_artifact_smart_routing END || '|' || "
                "CASE WHEN last_proof_cleanup_token IS NULL THEN 'none' ELSE "
                "'cursor:' || last_proof_cleanup_revision END || '|' || "
                "COALESCE(last_proof_detail, 'none') FROM host_command_effects ORDER BY effect_id"
            ),
        )
        self.assert_sql_rejected(
            "UPDATE host_command_effects SET "
            "last_proof_desired_artifact_source_generation=NULL "
            f"WHERE effect_id='e1:{'1' * 32}';",
            "CHECK constraint failed",
        )

    def test_unknown_and_not_applied_proof_detail_shapes_are_exact(self) -> None:
        now = 1_700_000_000_000
        expires = now + 60_000
        unknown_id = f"m1:{now}:{expires}:{'7' * 32}"
        ready_id = f"m1:{now + 1}:{expires + 1}:{'8' * 32}"
        unknown_fingerprint = "sha256:" + "7" * 64
        ready_fingerprint = "sha256:" + "8" * 64
        commands = (
            "INSERT INTO host_commands(logical_id,operation,payload_fingerprint,"
            "canonical_payload,phase,state,created_unix_ms,updated_unix_ms,expires_unix_ms) VALUES("
            f"'{unknown_id}','OPERATION_UPDATE_UI_PREFERENCES','{unknown_fingerprint}','{{}}',"
            f"'dispatched','running',{now},{now},{expires});"
            "INSERT INTO host_commands(logical_id,operation,payload_fingerprint,"
            "canonical_payload,phase,state,created_unix_ms,updated_unix_ms,expires_unix_ms) VALUES("
            f"'{ready_id}','OPERATION_UPDATE_UI_PREFERENCES','{ready_fingerprint}','{{}}',"
            f"'dispatched','running',{now + 1},{now + 1},{expires + 1});"
        )
        unknown = (
            "INSERT INTO host_command_effects("
            "effect_id,command_logical_id,command_ordinal,command_operation,"
            "command_payload_fingerprint,command_created_unix_ms,command_expires_unix_ms,"
            "kind,state,attempt,lease_owner,lease_until_unix_ms,created_unix_ms,updated_unix_ms,"
            "detail,last_proof_id,last_proof_outcome,last_proof_observed_unix_ms,"
            "last_proof_claim_fingerprint,last_proof_external_witness,last_proof_detail) VALUES("
            f"'e1:{'7' * 32}','{unknown_id}',1,'OPERATION_UPDATE_UI_PREFERENCES',"
            f"'{unknown_fingerprint}',{now},{expires},'publish_notification','unknown',1,"
            f"'worker-7',{now + 10_000},{now},{now + 1},'outcome uncertain',"
            f"'p1:{'7' * 32}','unknown',{now + 1},'sha256:{'7' * 64}',"
            "'notification:unknown','outcome uncertain');"
        )
        ready = (
            "INSERT INTO host_command_effects("
            "effect_id,command_logical_id,command_ordinal,command_operation,"
            "command_payload_fingerprint,command_created_unix_ms,command_expires_unix_ms,"
            "kind,state,attempt,created_unix_ms,updated_unix_ms,last_proof_id,last_proof_outcome,"
            "last_proof_observed_unix_ms,last_proof_claim_fingerprint,"
            "last_proof_external_witness) VALUES("
            f"'e1:{'8' * 32}','{ready_id}',1,'OPERATION_UPDATE_UI_PREFERENCES',"
            f"'{ready_fingerprint}',{now + 1},{expires + 1},'publish_notification','ready',1,"
            f"{now + 1},{now + 2},'p1:{'8' * 32}','not_applied',{now + 2},"
            f"'sha256:{'8' * 64}','notification:not-applied');"
        )
        completed = self.execute(commands + unknown + ready)
        self.assertEqual(0, completed.returncode, completed.stderr)
        self.assertEqual(
            ["not_applied|none", "unknown|outcome uncertain"],
            self.query(
                "SELECT last_proof_outcome || '|' || COALESCE(last_proof_detail, 'none') "
                "FROM host_command_effects ORDER BY last_proof_outcome"
            ),
        )
        self.assert_sql_rejected(
            "UPDATE host_command_effects SET last_proof_detail=NULL "
            f"WHERE effect_id='e1:{'7' * 32}';",
            "CHECK constraint failed",
        )
        self.assert_sql_rejected(
            "UPDATE host_command_effects SET last_proof_detail='must stay absent' "
            f"WHERE effect_id='e1:{'8' * 32}';",
            "CHECK constraint failed",
        )

    def test_native_terminal_owner_mapping_and_rollback_success_proof_are_exact(self) -> None:
        now = 1_700_000_000_000
        expires = now + 60_000
        lineage = "s1:0123456789abcdef0123456789abcdef"
        artifact = "a" * 64
        start_id = f"m1:{now}:{expires}:{'1' * 32}"
        rollback_id = f"m1:{now + 1}:{expires + 1}:{'2' * 32}"
        start_fingerprint = "sha256:" + "1" * 64
        rollback_fingerprint = "sha256:" + "2" * 64
        commands = (
            "INSERT INTO host_commands(logical_id,operation,payload_fingerprint,"
            "canonical_payload,phase,state,created_unix_ms,updated_unix_ms,expires_unix_ms) VALUES("
            f"'{start_id}','OPERATION_START_TUNNEL','{start_fingerprint}','{{}}',"
            f"'dispatched','running',{now},{now},{expires});"
            "INSERT INTO host_commands(logical_id,operation,payload_fingerprint,"
            "canonical_payload,phase,state,created_unix_ms,updated_unix_ms,expires_unix_ms) VALUES("
            f"'{rollback_id}','OPERATION_APPLY_TUNNEL_PREFERENCES','{rollback_fingerprint}',"
            f"'{{}}','dispatched','running',{now + 1},{now + 1},{expires + 1});"
        )
        start_failure = (
            "INSERT INTO host_command_effects(effect_id,command_logical_id,command_ordinal,"
            "command_operation,command_payload_fingerprint,command_created_unix_ms,"
            "command_expires_unix_ms,kind,state,attempt,lease_owner,lease_until_unix_ms,"
            "created_unix_ms,updated_unix_ms,terminal_unix_ms,detail,last_proof_id,"
            "last_proof_outcome,last_proof_observed_unix_ms,last_proof_claim_fingerprint,"
            "last_proof_external_witness,last_proof_native_owner_observation,last_proof_detail) VALUES("
            f"'e1:{'1' * 32}','{start_id}',1,'OPERATION_START_TUNNEL','{start_fingerprint}',"
            f"{now},{expires},'start_native_tunnel','failed_terminal',1,'worker-start',"
            f"{now + 10_000},{now},{now + 2},{now + 2},'native start was not applied',"
            f"'p1:{'1' * 32}','failed_terminal',{now + 2},'sha256:{'3' * 64}',"
            "'native:start-not-applied','desired_owner_not_applied',"
            "'native start was not applied');"
        )
        rollback_success = (
            "INSERT INTO host_command_effects(effect_id,command_logical_id,command_ordinal,"
            "command_operation,command_payload_fingerprint,command_created_unix_ms,"
            "command_expires_unix_ms,kind,state,attempt,lease_owner,lease_until_unix_ms,"
            "created_unix_ms,updated_unix_ms,terminal_unix_ms,last_proof_id,last_proof_outcome,"
            "last_proof_observed_unix_ms,last_proof_claim_fingerprint,last_proof_external_witness,"
            "last_proof_desired_artifact_sha256,last_proof_desired_artifact_size_bytes,"
            "last_proof_desired_artifact_source_lineage,"
            "last_proof_desired_artifact_source_generation,"
            "last_proof_desired_artifact_smart_routing) VALUES("
            f"'e1:{'2' * 32}','{rollback_id}',1,'OPERATION_APPLY_TUNNEL_PREFERENCES',"
            f"'{rollback_fingerprint}',{now + 1},{expires + 1},'rollback_native_tunnel',"
            f"'succeeded',1,'worker-rollback',{now + 10_000},{now + 1},{now + 3},{now + 3},"
            f"'p1:{'2' * 32}','succeeded',{now + 3},'sha256:{'4' * 64}',"
            f"'native:rollback-restored','{artifact}',1,'{lineage}',7,0);"
        )
        completed = self.execute(commands + start_failure + rollback_success)
        self.assertEqual(0, completed.returncode, completed.stderr)
        self.assertEqual(
            ["rollback_native_tunnel|succeeded", "start_native_tunnel|failed_terminal"],
            self.query(
                "SELECT kind || '|' || state FROM host_command_effects ORDER BY kind"
            ),
        )
        self.assert_sql_rejected(
            "UPDATE host_command_effects SET last_proof_native_owner_observation=NULL "
            f"WHERE effect_id='e1:{'1' * 32}';",
            "CHECK constraint failed",
        )
        self.assert_sql_rejected(
            "UPDATE host_command_effects SET "
            "last_proof_native_owner_observation='cleanup_owner_retained' "
            f"WHERE effect_id='e1:{'1' * 32}';",
            "CHECK constraint failed",
        )


if __name__ == "__main__":
    unittest.main()
