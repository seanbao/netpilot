package app.netpilot.android

import android.content.Context
import android.database.sqlite.SQLiteDatabase

internal object AndroidPlatformStateSqliteSchema {
    const val DATABASE_VERSION = 14
    const val STARTUP_SELF_TEST_DATABASE_VERSION = 14
    const val QUICK_SETTINGS_DATABASE_VERSION = 11
    const val PROFILE_INTRODUCTION_DATABASE_VERSION = 13
    private const val HOST_GC_WITNESS_TABLE = "host_history_gc_witnesses"
    private val HOST_GC_WITNESS_TRIGGERS = setOf(
        "host_history_gc_witnesses_capacity", "host_history_gc_witnesses_immutable",
    )
    const val ASSET_NAME = "android-platform-state-v1.sql"
    const val NATIVE_RUNTIME_ASSET_NAME = "android-platform-state-v2-native-runtime.sql"
    const val HOST_GC_ASSET_NAME = "android-platform-state-v12-host-gc.sql"
    val ASSET_NAMES = listOf(ASSET_NAME, NATIVE_RUNTIME_ASSET_NAME, HOST_GC_ASSET_NAME)

    fun readCanonicalSQL(context: Context): String = ASSET_NAMES.joinToString("\n") { asset ->
        context.applicationContext.assets.open(asset)
            .bufferedReader(Charsets.UTF_8)
            .use { it.readText() }
    }

    val tables: Set<String> = setOf(
        "host_history_gc_witnesses",
        "platform_meta",
        "host_history_cardinality",
        "platform_preferences",
        "routing_policy_handoff",
        "tunnel_artifacts",
        "tunnel_session",
        "vpn_permission_requests",
        "host_commands",
        "host_command_effect_manifests",
        "host_command_effects",
        "artifact_lifecycle_state",
        "artifact_lifecycle_references",
        "host_lifecycle_ownership",
        "corrupt_tunnel_snapshot",
        "native_runtime_receipts",
        "native_runtime_state",
    )

    private val expectedColumns: Map<String, Set<String>> = mapOf(
        "host_history_gc_witnesses" to setOf(
            "event_id", "format_version", "recorded_unix_ms", "retain_until_unix_ms",
            "host_lineage_sha256", "predecessor_generation", "candidate_generation",
            "payload_bytes", "payload_sha256", "payload",
        ),
        "platform_meta" to setOf(
            "singleton",
            "schema_version",
            "host_lineage",
            "host_generation",
            "dedupe_floor_unix_ms",
            "effect_history_floor_unix_ms",
        ),
        "host_history_cardinality" to setOf(
            "singleton",
            "command_count",
            "effect_count",
            "mutation_revision",
            "sealed_revision",
        ),
        "platform_preferences" to setOf(
            "singleton",
            "language_tag",
            "smart_routing",
            "generation",
            "quick_settings_hint_acknowledged",
            PROFILE_INTRODUCTION_SHA256_COLUMN,
            STARTUP_SELF_TEST_DISABLED_COLUMN,
        ),
        "routing_policy_handoff" to setOf(
            "singleton",
            "state",
            "legacy_smart_routing",
            "legacy_preferences_generation",
            "legacy_host_lineage",
            "legacy_host_generation",
            "core_mutation_logical_id",
            "core_state_lineage",
            "core_state_generation",
            "adoption_witness_sha256",
        ),
        "tunnel_artifacts" to setOf("sha256", "size_bytes", "config"),
        "tunnel_session" to setOf(
            "singleton",
            "phase",
            "token",
            "generation",
            "revision",
            "desired_artifact_sha256",
            "applied_artifact_sha256",
            "config_core_lineage",
            "config_core_generation",
            "profile_id",
            "smart_routing",
            "clash_port",
            "updated_unix_ms",
            "runtime_apply_state",
            "runtime_target_lineage",
            "runtime_target_generation",
            "runtime_applied_lineage",
            "runtime_applied_generation",
            "runtime_error",
            "runtime_recovery_required",
        ),
        "vpn_permission_requests" to setOf(
            "request_code",
            "session_token",
            "session_generation",
            "result_granted",
            "requested_unix_ms",
        ),
        "host_commands" to setOf(
            "logical_id",
            "operation",
            "payload_fingerprint",
            "canonical_payload",
            "phase",
            "state",
            "created_unix_ms",
            "updated_unix_ms",
            "expires_unix_ms",
            "terminal_unix_ms",
            "target_token",
            "target_generation",
            "target_revision",
            "target_updated_unix_ms",
            "result_json",
            "error_code",
            "error_message",
            "error_retryable",
        ),
        "host_command_effect_manifests" to setOf(
            "command_logical_id",
            "command_operation",
            "command_payload_fingerprint",
            "command_created_unix_ms",
            "command_expires_unix_ms",
            "effect_count",
            "last_ordinal",
        ),
        "host_command_effects" to setOf(
            "effect_id",
            "command_logical_id",
            "command_ordinal",
            "command_operation",
            "command_payload_fingerprint",
            "command_created_unix_ms",
            "command_expires_unix_ms",
            "kind",
            "state",
            "attempt",
            "lease_owner",
            "lease_until_unix_ms",
            "target_token",
            "target_generation",
            "target_revision",
            "target_updated_unix_ms",
            "desired_token",
            "desired_generation",
            "desired_revision",
            "desired_updated_unix_ms",
            "cleanup_token",
            "cleanup_generation",
            "cleanup_revision",
            "cleanup_updated_unix_ms",
            "desired_artifact_sha256",
            "desired_artifact_size_bytes",
            "desired_artifact_source_lineage",
            "desired_artifact_source_generation",
            "desired_artifact_smart_routing",
            "desired_artifact_content_sha256",
            "applied_artifact_sha256",
            "applied_artifact_size_bytes",
            "applied_artifact_source_lineage",
            "applied_artifact_source_generation",
            "applied_artifact_smart_routing",
            "applied_artifact_content_sha256",
            "created_unix_ms",
            "updated_unix_ms",
            "terminal_unix_ms",
            "detail",
            "last_proof_id",
            "last_proof_outcome",
            "last_proof_observed_unix_ms",
            "last_proof_claim_fingerprint",
            "last_proof_external_witness",
            "last_proof_native_owner_observation",
            "last_proof_permission_result",
            "last_proof_desired_artifact_sha256",
            "last_proof_desired_artifact_size_bytes",
            "last_proof_desired_artifact_source_lineage",
            "last_proof_desired_artifact_source_generation",
            "last_proof_desired_artifact_smart_routing",
            "last_proof_cleanup_token",
            "last_proof_cleanup_generation",
            "last_proof_cleanup_revision",
            "last_proof_cleanup_updated_unix_ms",
            "last_proof_detail",
            "last_proof_native_runtime_fence_fingerprint",
        ),
        "artifact_lifecycle_state" to setOf("singleton", "snapshot", "epoch"),
        "artifact_lifecycle_references" to setOf(
            "lifecycle_singleton",
            "lifecycle_epoch",
            "content_sha256",
            "content_size_bytes",
            "source_lineage",
            "source_generation",
            "smart_routing",
        ),
        "host_lifecycle_ownership" to setOf(
            "singleton",
            "execution_owner_logical_id",
            "reserved_stop_logical_id",
            "blocking_owner_logical_id",
            "blocking_effect_id",
            "cleanup_token",
            "cleanup_generation",
            "cleanup_revision",
            "cleanup_updated_unix_ms",
            "wait_reason",
        ),
        "corrupt_tunnel_snapshot" to setOf("singleton", "sha256", "size_bytes"),
        "native_runtime_receipts" to setOf(
            "authority_singleton",
            "effect_id",
            "attempt",
            "claim_fingerprint",
            "kind",
            "process_epoch",
            "service_generation",
            "origin",
            "phase",
            "resource_revision",
            "registered_unix_ms",
            "recorded_unix_ms",
            "external_witness_id",
            "recovery_authorization_fingerprint",
            "outcome_token",
            "outcome_generation",
            "outcome_revision",
            "outcome_updated_unix_ms",
            "outcome_artifact_sha256",
            "outcome_artifact_size_bytes",
            "outcome_source_lineage",
            "outcome_source_generation",
            "outcome_smart_routing",
            "detail",
        ),
        "native_runtime_state" to setOf(
            "singleton",
            "process_epoch",
            "process_started_unix_ms",
            "service_generation",
            "lifecycle",
            "resource_revision",
            "active_effect_id",
            "active_attempt",
            "active_claim_fingerprint",
            "active_kind",
            "active_process_epoch",
            "active_service_generation",
            "observed_token",
            "observed_generation",
            "observed_revision",
            "observed_updated_unix_ms",
            "observed_artifact_sha256",
            "observed_artifact_size_bytes",
            "observed_source_lineage",
            "observed_source_generation",
            "observed_smart_routing",
            "updated_unix_ms",
            "external_witness_id",
            "detail",
        ),
    )

    private val triggers = setOf(
        "host_history_gc_witnesses_capacity",
        "host_history_gc_witnesses_immutable",
        "host_commands_capacity",
        "host_commands_identity_insert_guard",
        "host_commands_identity_update_guard",
        "host_commands_cardinality_insert",
        "host_commands_cardinality_delete",
        "host_commands_mutation_update",
        "host_command_effects_capacity",
        "host_command_effects_identity_insert_guard",
        "host_command_effects_identity_update_guard",
        "host_command_effects_cardinality_insert",
        "host_command_effects_cardinality_delete",
        "host_command_effects_mutation_update",
        "host_command_effect_manifests_mutation_insert",
        "host_command_effect_manifests_mutation_update",
        "host_command_effect_manifests_mutation_delete",
        "host_lifecycle_ownership_mutation_insert",
        "host_lifecycle_ownership_mutation_update",
        "host_lifecycle_ownership_mutation_delete",
        "artifact_lifecycle_references_capacity",
        "permission_requests_capacity",
        "tunnel_artifacts_immutable",
        "tunnel_artifacts_capacity",
        "native_runtime_receipts_capacity",
        "native_runtime_receipts_claim_guard",
        "native_runtime_receipts_transition_guard",
        "native_runtime_receipts_delete_guard",
        "native_runtime_state_transition_guard",
        "native_runtime_state_delete_guard",
        "host_commands_history_floor_insert_guard",
        "host_commands_history_floor_update_guard",
        "host_command_effects_history_floor_insert_guard",
        "host_command_effects_history_floor_update_guard",
        "platform_meta_history_floor_insert_guard",
        "platform_meta_history_floor_update_guard",
    )

    private val v5HistoryFloorTriggers = setOf(
        "host_commands_history_floor_insert_guard",
        "host_commands_history_floor_update_guard",
        "host_command_effects_history_floor_insert_guard",
        "host_command_effects_history_floor_update_guard",
        "platform_meta_history_floor_insert_guard",
        "platform_meta_history_floor_update_guard",
    )
    private val v7HostCardinalityTriggers = setOf(
        "host_commands_identity_insert_guard",
        "host_commands_identity_update_guard",
        "host_commands_cardinality_insert",
        "host_commands_cardinality_delete",
        "host_commands_mutation_update",
        "host_command_effects_identity_insert_guard",
        "host_command_effects_identity_update_guard",
        "host_command_effects_cardinality_insert",
        "host_command_effects_cardinality_delete",
        "host_command_effects_mutation_update",
        "host_command_effect_manifests_mutation_insert",
        "host_command_effect_manifests_mutation_update",
        "host_command_effect_manifests_mutation_delete",
        "host_lifecycle_ownership_mutation_insert",
        "host_lifecycle_ownership_mutation_update",
        "host_lifecycle_ownership_mutation_delete",
    )
    private val v11Tables = tables - HOST_GC_WITNESS_TABLE
    private val v11Triggers = triggers - HOST_GC_WITNESS_TRIGGERS
    private val v13ExpectedColumns = expectedColumns.mapValues { (table, columns) ->
        if (table == "platform_preferences") columns - STARTUP_SELF_TEST_DISABLED_COLUMN else columns
    }
    private val v12ExpectedColumns = v13ExpectedColumns.mapValues { (table, columns) ->
        if (table == "platform_preferences") columns - PROFILE_INTRODUCTION_SHA256_COLUMN else columns
    }
    private val v11ExpectedColumns = v12ExpectedColumns.filterKeys { it in v11Tables }
    private val v9Tables = v11Tables - ROUTING_POLICY_HANDOFF_TABLE
    private val v10ExpectedColumns = v11ExpectedColumns.mapValues { (table, columns) ->
        if (table == "platform_preferences") {
            columns - QUICK_SETTINGS_HINT_ACKNOWLEDGED_COLUMN
        } else {
            columns
        }
    }
    private val v9ExpectedColumns = v10ExpectedColumns.filterKeys { it in v9Tables }
    private val v6Tables = v9Tables - HOST_HISTORY_CARDINALITY_TABLE
    private val v6Triggers = v11Triggers - v7HostCardinalityTriggers
    private val v6ExpectedColumns = v10ExpectedColumns.filterKeys { it in v6Tables }
    private val legacyTriggers = v6Triggers - v5HistoryFloorTriggers
    private val legacyExpectedColumns = v6ExpectedColumns.mapValues { (table, columns) ->
        if (table == "platform_meta") columns - "effect_history_floor_unix_ms" else columns
    }

    private val indexes = setOf(
        "host_commands_created_index",
        "host_commands_permission_owner_index",
        "host_command_effects_ready_index",
        "host_command_effects_one_open_per_command",
        "host_command_effects_desired_content_index",
        "host_command_effects_applied_content_index",
        "artifact_lifecycle_references_content_index",
        "native_runtime_receipts_one_open_per_service",
        "native_runtime_receipts_one_per_claim",
        "native_runtime_receipts_gc_index",
    )
    private val v6Inventory = v6Tables + v6Triggers + indexes
    private val legacyInventory = v6Tables + legacyTriggers + indexes

    fun create(db: SQLiteDatabase, sql: String) {
        val statements = statements(sql)
        if (statements.isEmpty()) schemaFailure("platform-state schema asset is empty")
        statements.forEach(db::execSQL)
    }

    fun validate(db: SQLiteDatabase, canonicalSchemaSQL: String) =
        validateCurrentInventory(db, canonicalSchemaSQL, DATABASE_VERSION, expectedColumns)

    private fun validateCurrentInventory(
        db: SQLiteDatabase,
        canonicalSchemaSQL: String,
        version: Int,
        columns: Map<String, Set<String>>,
    ) {
        if (db.version != version) {
            schemaFailure("unsupported platform-state database version ${db.version}")
        }
        requireExactObjects(db, "table", tables, allowed = setOf("android_metadata"))
        requireExactObjects(db, "trigger", triggers)
        requireExactObjects(db, "index", indexes, allowSqliteInternal = true)
        requireCanonicalDefinitions(db, canonicalSchemaSQL, tables + triggers + indexes)
        requireExactColumns(db, columns)
        val quickCheck = scalarString(db, "PRAGMA quick_check(1)")
        if (quickCheck != "ok") schemaFailure("platform-state quick_check failed: $quickCheck")
        db.rawQuery("PRAGMA foreign_key_check", null).use { cursor ->
            if (cursor.moveToFirst()) schemaFailure("platform-state foreign key check failed")
        }
        validateCardinality(db)
        AndroidHostHistoryGcWitnessSqliteDataAccess(db).readWindow()
    }

    /** Exact, data-preserving migration. No unknown v1 DDL is ever rewritten in place. */
    fun migrateV1ToV2(db: SQLiteDatabase, canonicalSchemaSQL: String) {
        requireMigrationTransaction(db, "v1 to v2")
        val legacySQL = legacyV1CanonicalSQL(canonicalSchemaSQL)
        validateV1(db, legacySQL)

        val effectColumns = tableColumnsInOrder(db, "host_command_effects")
        val ownershipColumns = tableColumnsInOrder(db, "host_lifecycle_ownership")
        db.execSQL(
            "CREATE TEMP TABLE netpilot_v1_effects AS SELECT * FROM host_command_effects",
        )
        db.execSQL(
            "CREATE TEMP TABLE netpilot_v1_ownership AS SELECT * FROM host_lifecycle_ownership",
        )
        db.execSQL("DROP TABLE host_lifecycle_ownership")
        db.execSQL("DROP TABLE host_command_effects")

        // A chained v1 -> v5 open must still materialize an exact v2 database at this boundary.
        // Installing newer CHECKs or triggers early creates a hybrid schema that cannot be audited
        // and can reject rows that were valid at the source version.
        val v2SchemaSQL = legacyV2CanonicalSQL(canonicalSchemaSQL)
        val definitions = canonicalDefinitions(v2SchemaSQL)
        listOf(
            "host_command_effects",
            "host_command_effects_ready_index",
            "host_command_effects_one_open_per_command",
            "host_command_effects_desired_content_index",
            "host_command_effects_applied_content_index",
            "host_command_effects_capacity",
        ).forEach { name -> db.execSQL(definitions.getValue(name).sql) }
        val effectProjection = effectColumns.joinToString(", ")
        db.execSQL(
            "INSERT INTO host_command_effects ($effectProjection) " +
                "SELECT $effectProjection FROM netpilot_v1_effects",
        )

        db.execSQL(definitions.getValue("host_lifecycle_ownership").sql)
        val ownershipProjection = ownershipColumns.joinToString(", ")
        db.execSQL(
            "INSERT INTO host_lifecycle_ownership ($ownershipProjection) " +
                "SELECT $ownershipProjection FROM netpilot_v1_ownership",
        )

        (tables + triggers + indexes)
            .filter { name -> name.startsWith("native_runtime_") }
            .sortedBy { name -> canonicalObjectOrder(name) }
            .forEach { name -> db.execSQL(definitions.getValue(name).sql) }

        db.execSQL("DROP TABLE temp.netpilot_v1_effects")
        db.execSQL("DROP TABLE temp.netpilot_v1_ownership")

        db.version = V2_DATABASE_VERSION
        validateV2(db, v2SchemaSQL)
    }

    /**
     * Rebuild the only v2 table whose semantic constraint changed. A preferences-only reload can
     * replace the exact artifact while retaining its Core StateVersion, so pending/failed rows may
     * legitimately retain an applied generation equal to the target generation.
     */
    fun migrateV2ToV3(db: SQLiteDatabase, canonicalSchemaSQL: String) {
        requireMigrationTransaction(db, "v2 to v3")
        val v2SchemaSQL = legacyV2CanonicalSQL(canonicalSchemaSQL)
        val v3SchemaSQL = legacyV3CanonicalSQL(canonicalSchemaSQL)
        validateV2(db, v2SchemaSQL)

        val sessionColumns = tableColumnsInOrder(db, "tunnel_session")
        val permissionColumns = tableColumnsInOrder(db, "vpn_permission_requests")
        db.execSQL(
            "CREATE TEMP TABLE netpilot_v2_tunnel_session AS SELECT * FROM tunnel_session",
        )
        db.execSQL(
            "CREATE TEMP TABLE netpilot_v2_permission_requests AS " +
                "SELECT * FROM vpn_permission_requests",
        )

        // vpn_permission_requests is the sole child of tunnel_session. Drop it first so foreign-key
        // enforcement remains enabled throughout the migration instead of opening an unsafe window.
        db.execSQL("DROP TABLE vpn_permission_requests")
        db.execSQL("DROP TABLE tunnel_session")

        val definitions = canonicalDefinitions(v3SchemaSQL)
        listOf(
            "tunnel_session",
            "vpn_permission_requests",
            "permission_requests_capacity",
        ).forEach { name -> db.execSQL(definitions.getValue(name).sql) }

        val sessionProjection = sessionColumns.joinToString(", ")
        db.execSQL(
            "INSERT INTO tunnel_session ($sessionProjection) " +
                "SELECT $sessionProjection FROM netpilot_v2_tunnel_session",
        )
        val permissionProjection = permissionColumns.joinToString(", ")
        db.execSQL(
            "INSERT INTO vpn_permission_requests ($permissionProjection) " +
                "SELECT $permissionProjection FROM netpilot_v2_permission_requests",
        )

        db.execSQL("DROP TABLE temp.netpilot_v2_tunnel_session")
        db.execSQL("DROP TABLE temp.netpilot_v2_permission_requests")

        db.version = V3_DATABASE_VERSION
        validateV3(db, v3SchemaSQL)
    }

    /**
     * Rebuilds the two Host identity tables whose operation CHECK widened in v4 while retaining
     * every Authority row. Foreign keys remain enabled for the entire outer transaction: all
     * dependent children are staged and removed before their parents, then restored parent-first.
     * The native state table is unchanged; only its exact transition guard is replaced.
     */
    fun migrateV3ToV4(
        db: SQLiteDatabase,
        canonicalSchemaSQL: String,
        onCheckpoint: (AndroidPlatformStateV4MigrationCheckpoint) -> Unit = {},
    ) {
        requireMigrationTransaction(db, "v3 to v4")
        val v3SchemaSQL = legacyV3CanonicalSQL(canonicalSchemaSQL)
        val v4SchemaSQL = legacyV4CanonicalSQL(canonicalSchemaSQL)
        validateV3(db, v3SchemaSQL)

        val retainedTables = listOf(
            "host_commands",
            "host_command_effects",
            "host_command_effect_manifests",
            "host_lifecycle_ownership",
        )
        val retainedColumns = retainedTables.associateWith { table ->
            tableColumnsInOrder(db, table)
        }
        retainedTables.forEach { table ->
            db.execSQL("CREATE TEMP TABLE netpilot_v3_$table AS SELECT * FROM $table")
        }
        onCheckpoint(AndroidPlatformStateV4MigrationCheckpoint.RowsStaged)

        // Drop every child before host_commands. Keeping foreign_keys enabled means any missed
        // dependency aborts here instead of silently cascading or leaving a dangling reference.
        listOf(
            "host_lifecycle_ownership",
            "host_command_effect_manifests",
            "host_command_effects",
            "host_commands",
        ).forEach { table -> db.execSQL("DROP TABLE $table") }

        val definitions = canonicalDefinitions(v4SchemaSQL)
        createCanonicalObjects(
            db,
            definitions,
            listOf(
                "host_commands",
                "host_commands_created_index",
                "host_commands_permission_owner_index",
                "host_commands_capacity",
            ),
        )
        restoreStagedTable(db, "host_commands", retainedColumns.getValue("host_commands"))

        createCanonicalObjects(
            db,
            definitions,
            listOf(
                "host_command_effects",
                "host_command_effects_ready_index",
                "host_command_effects_one_open_per_command",
                "host_command_effects_desired_content_index",
                "host_command_effects_applied_content_index",
                "host_command_effects_capacity",
            ),
        )
        restoreStagedTable(
            db,
            "host_command_effects",
            retainedColumns.getValue("host_command_effects"),
        )

        createCanonicalObjects(db, definitions, listOf("host_command_effect_manifests"))
        restoreStagedTable(
            db,
            "host_command_effect_manifests",
            retainedColumns.getValue("host_command_effect_manifests"),
        )

        createCanonicalObjects(db, definitions, listOf("host_lifecycle_ownership"))
        restoreStagedTable(
            db,
            "host_lifecycle_ownership",
            retainedColumns.getValue("host_lifecycle_ownership"),
        )

        db.execSQL("DROP TRIGGER native_runtime_state_transition_guard")
        db.execSQL(definitions.getValue("native_runtime_state_transition_guard").sql)
        onCheckpoint(AndroidPlatformStateV4MigrationCheckpoint.ObjectsRebuilt)

        retainedTables.forEach { table ->
            db.execSQL("DROP TABLE temp.netpilot_v3_$table")
        }
        db.version = V4_DATABASE_VERSION
        validateV4(db, v4SchemaSQL)
        onCheckpoint(AndroidPlatformStateV4MigrationCheckpoint.Validated)
    }

    /**
     * Adds the Host effect-history floor without rebuilding platform_meta. SQLite appends the exact
     * canonical v5 column definition transactionally, so every v4 row and every enabled foreign key
     * remains intact. The floor guards are installed only after the column exists.
     */
    fun migrateV4ToV5(
        db: SQLiteDatabase,
        canonicalSchemaSQL: String,
        onCheckpoint: (AndroidPlatformStateV5MigrationCheckpoint) -> Unit = {},
    ) {
        requireMigrationTransaction(db, "v4 to v5")
        val v4SchemaSQL = legacyV4CanonicalSQL(canonicalSchemaSQL)
        validateV4(db, v4SchemaSQL)

        db.execSQL(
            "ALTER TABLE platform_meta ADD COLUMN effect_history_floor_unix_ms " +
                "INTEGER NOT NULL DEFAULT 0 CHECK (effect_history_floor_unix_ms >= 0)",
        )
        onCheckpoint(AndroidPlatformStateV5MigrationCheckpoint.FloorAdded)

        val definitions = canonicalDefinitions(canonicalSchemaSQL)
        v5HistoryFloorTriggers.sorted().forEach { name ->
            db.execSQL(definitions.getValue(name).sql)
        }
        onCheckpoint(AndroidPlatformStateV5MigrationCheckpoint.GuardsInstalled)

        db.version = V5_DATABASE_VERSION
        validateV5(db, legacyV5CanonicalSQL(canonicalSchemaSQL))
        onCheckpoint(AndroidPlatformStateV5MigrationCheckpoint.Validated)
    }

    /** Data-preserving rebuild for the three operation-constraint tables widened in v6. */
    fun migrateV5ToV6(
        db: SQLiteDatabase,
        canonicalSchemaSQL: String,
        onCheckpoint: (AndroidPlatformStateV6MigrationCheckpoint) -> Unit = {},
    ) {
        requireMigrationTransaction(db, "v5 to v6")
        val v5SchemaSQL = legacyV5CanonicalSQL(canonicalSchemaSQL)
        val v6SchemaSQL = legacyV6CanonicalSQL(canonicalSchemaSQL)
        validateV5(db, v5SchemaSQL)

        val retainedTables = listOf(
            "host_commands",
            "host_command_effects",
            "host_command_effect_manifests",
            "host_lifecycle_ownership",
        )
        val retainedColumns = retainedTables.associateWith { table ->
            tableColumnsInOrder(db, table)
        }
        retainedTables.forEach { table ->
            db.execSQL("CREATE TEMP TABLE netpilot_v5_$table AS SELECT * FROM $table")
        }
        onCheckpoint(AndroidPlatformStateV6MigrationCheckpoint.RowsStaged)

        listOf(
            "host_lifecycle_ownership",
            "host_command_effect_manifests",
            "host_command_effects",
            "host_commands",
        ).forEach { table -> db.execSQL("DROP TABLE $table") }

        // Rebuild an exact v6 boundary. Installing the v7 counter-backed guards before their
        // singleton exists would produce an unauditable hybrid schema and reject staged rows.
        val definitions = canonicalDefinitions(v6SchemaSQL)
        createCanonicalObjects(
            db,
            definitions,
            listOf(
                "host_commands",
                "host_commands_created_index",
                "host_commands_permission_owner_index",
                "host_commands_capacity",
                "host_commands_history_floor_insert_guard",
                "host_commands_history_floor_update_guard",
            ),
        )
        restoreStagedTable(
            db,
            "host_commands",
            retainedColumns.getValue("host_commands"),
            "netpilot_v5",
        )

        createCanonicalObjects(
            db,
            definitions,
            listOf(
                "host_command_effects",
                "host_command_effects_ready_index",
                "host_command_effects_one_open_per_command",
                "host_command_effects_desired_content_index",
                "host_command_effects_applied_content_index",
                "host_command_effects_capacity",
                "host_command_effects_history_floor_insert_guard",
                "host_command_effects_history_floor_update_guard",
            ),
        )
        restoreStagedTable(
            db,
            "host_command_effects",
            retainedColumns.getValue("host_command_effects"),
            "netpilot_v5",
        )

        createCanonicalObjects(db, definitions, listOf("host_command_effect_manifests"))
        restoreStagedTable(
            db,
            "host_command_effect_manifests",
            retainedColumns.getValue("host_command_effect_manifests"),
            "netpilot_v5",
        )
        createCanonicalObjects(db, definitions, listOf("host_lifecycle_ownership"))
        restoreStagedTable(
            db,
            "host_lifecycle_ownership",
            retainedColumns.getValue("host_lifecycle_ownership"),
            "netpilot_v5",
        )
        onCheckpoint(AndroidPlatformStateV6MigrationCheckpoint.ObjectsRebuilt)

        retainedTables.forEach { table -> db.execSQL("DROP TABLE temp.netpilot_v5_$table") }
        db.version = V6_DATABASE_VERSION
        validateV6(db, v6SchemaSQL)
        onCheckpoint(AndroidPlatformStateV6MigrationCheckpoint.Validated)
    }

    /**
     * Replaces the v6 aggregate capacity scans with a transactionally maintained O(1) witness.
     * The singleton is seeded from the retained rows before either legacy guard is removed, so a
     * failure at any checkpoint rolls the whole database back to an exact, reopenable v6 state.
     */
    fun migrateV6ToV7(
        db: SQLiteDatabase,
        canonicalSchemaSQL: String,
        onCheckpoint: (AndroidPlatformStateV7MigrationCheckpoint) -> Unit = {},
    ) {
        requireMigrationTransaction(db, "v6 to v7")
        val v6SchemaSQL = legacyV6CanonicalSQL(canonicalSchemaSQL)
        val v7SchemaSQL = legacyV7CanonicalSQL(canonicalSchemaSQL)
        validateV6(db, v6SchemaSQL)
        val definitions = canonicalDefinitions(v7SchemaSQL)

        createCanonicalObjects(db, definitions, listOf(HOST_HISTORY_CARDINALITY_TABLE))
        db.execSQL(
            """
            INSERT INTO host_history_cardinality(
                singleton, command_count, effect_count, mutation_revision, sealed_revision
            )
            SELECT 1,
                   (SELECT count(*) FROM host_commands),
                   (SELECT count(*) FROM host_command_effects),
                   0,
                   0
            """.trimIndent(),
        )
        onCheckpoint(AndroidPlatformStateV7MigrationCheckpoint.CardinalitySeeded)

        db.execSQL("DROP TRIGGER host_commands_capacity")
        db.execSQL("DROP TRIGGER host_command_effects_capacity")
        createCanonicalObjects(
            db,
            definitions,
            listOf(
                "host_commands_capacity",
                "host_commands_identity_insert_guard",
                "host_commands_identity_update_guard",
                "host_commands_cardinality_insert",
                "host_commands_cardinality_delete",
                "host_commands_mutation_update",
                "host_command_effects_capacity",
                "host_command_effects_identity_insert_guard",
                "host_command_effects_identity_update_guard",
                "host_command_effects_cardinality_insert",
                "host_command_effects_cardinality_delete",
                "host_command_effects_mutation_update",
                "host_command_effect_manifests_mutation_insert",
                "host_command_effect_manifests_mutation_update",
                "host_command_effect_manifests_mutation_delete",
                "host_lifecycle_ownership_mutation_insert",
                "host_lifecycle_ownership_mutation_update",
                "host_lifecycle_ownership_mutation_delete",
            ),
        )
        onCheckpoint(AndroidPlatformStateV7MigrationCheckpoint.GuardsReplaced)

        db.version = V7_DATABASE_VERSION
        validateV7(db, v7SchemaSQL)
        onCheckpoint(AndroidPlatformStateV7MigrationCheckpoint.Validated)
    }

    /**
     * Widens only the sealed native-receipt claim guard. An active native Stop may be sealed before
     * lease expiry solely while the same process has an exact Detached runtime checkpoint; every
     * other effect and runtime lifecycle retains the v7 rule.
     */
    fun migrateV7ToV8(
        db: SQLiteDatabase,
        canonicalSchemaSQL: String,
        onCheckpoint: (AndroidPlatformStateV8MigrationCheckpoint) -> Unit = {},
    ) {
        requireMigrationTransaction(db, "v7 to v8")
        val v7SchemaSQL = legacyV7CanonicalSQL(canonicalSchemaSQL)
        val v8SchemaSQL = legacyV8CanonicalSQL(canonicalSchemaSQL)
        validateV7(db, v7SchemaSQL)
        val definitions = canonicalDefinitions(v8SchemaSQL)

        db.execSQL("DROP TRIGGER native_runtime_receipts_claim_guard")
        db.execSQL(definitions.getValue("native_runtime_receipts_claim_guard").sql)
        onCheckpoint(AndroidPlatformStateV8MigrationCheckpoint.ClaimGuardReplaced)

        db.version = V8_DATABASE_VERSION
        validateV8(db, v8SchemaSQL)
        onCheckpoint(AndroidPlatformStateV8MigrationCheckpoint.Validated)
    }

    /**
     * Allows the exact Detached checkpoint of the current process to seal an active Stop retained
     * by a superseded process. The receipt remains bound to the old claim epoch while its commit
     * fence binds the current owner-free runtime row.
     */
    fun migrateV8ToV9(
		db: SQLiteDatabase,
		canonicalSchemaSQL: String,
	) {
		migrateV8ToV9(db, canonicalSchemaSQL) {}
		migrateV9ToV10(db, canonicalSchemaSQL)
		migrateV10ToV11(db, canonicalSchemaSQL)
	}

	fun migrateV8ToV9(
        db: SQLiteDatabase,
        canonicalSchemaSQL: String,
		onCheckpoint: (AndroidPlatformStateV9MigrationCheckpoint) -> Unit,
    ) {
        requireMigrationTransaction(db, "v8 to v9")
        val v8SchemaSQL = legacyV8CanonicalSQL(canonicalSchemaSQL)
        validateV8(db, v8SchemaSQL)
        val v9SchemaSQL = legacyV9CanonicalSQL(canonicalSchemaSQL)
        val definitions = canonicalDefinitions(v9SchemaSQL)

        db.execSQL("DROP TRIGGER native_runtime_receipts_claim_guard")
        db.execSQL(definitions.getValue("native_runtime_receipts_claim_guard").sql)
        onCheckpoint(AndroidPlatformStateV9MigrationCheckpoint.ClaimGuardReplaced)

        db.version = V9_DATABASE_VERSION
        validateV9(db, v9SchemaSQL)
        onCheckpoint(AndroidPlatformStateV9MigrationCheckpoint.Validated)
    }

    /** Installs the single Host-side routing-policy handoff row without changing legacy evidence. */
    fun migrateV9ToV10(
        db: SQLiteDatabase,
        canonicalSchemaSQL: String,
        onCheckpoint: (AndroidPlatformStateV10MigrationCheckpoint) -> Unit = {},
    ) {
        requireMigrationTransaction(db, "v9 to v10")
        val v9SchemaSQL = legacyV9CanonicalSQL(canonicalSchemaSQL)
        validateV9(db, v9SchemaSQL)
        val v10SchemaSQL = legacyV10CanonicalSQL(canonicalSchemaSQL)
        val definition = canonicalDefinitions(v10SchemaSQL)
            .getValue(ROUTING_POLICY_HANDOFF_TABLE)
        db.execSQL(definition.sql)
        onCheckpoint(AndroidPlatformStateV10MigrationCheckpoint.TableInstalled)
        db.execSQL(
            """
            INSERT INTO routing_policy_handoff(
                singleton, state, legacy_smart_routing,
                legacy_preferences_generation, legacy_host_lineage,
                legacy_host_generation
            )
            SELECT meta.singleton, 'legacy', preferences.smart_routing,
                   preferences.generation, meta.host_lineage, meta.host_generation
            FROM platform_meta AS meta
            JOIN platform_preferences AS preferences
              ON preferences.singleton = meta.singleton
            WHERE meta.singleton = 1
            """.trimIndent(),
        )
        onCheckpoint(AndroidPlatformStateV10MigrationCheckpoint.LegacyWitnessSeeded)
        db.version = V10_DATABASE_VERSION
        validateV10(db, v10SchemaSQL)
        onCheckpoint(AndroidPlatformStateV10MigrationCheckpoint.Validated)
    }

    /** Adds a durable UI-only acknowledgement without changing any routing or tunnel evidence. */
    fun migrateV10ToV11(
        db: SQLiteDatabase,
        canonicalSchemaSQL: String,
        onCheckpoint: (AndroidPlatformStateV11MigrationCheckpoint) -> Unit = {},
    ) {
        requireMigrationTransaction(db, "v10 to v11")
        validateV10(db, legacyV10CanonicalSQL(canonicalSchemaSQL))
        db.execSQL(
            "ALTER TABLE platform_preferences ADD COLUMN " +
                "$QUICK_SETTINGS_HINT_ACKNOWLEDGED_COLUMN INTEGER NOT NULL DEFAULT 0 " +
                "CHECK ($QUICK_SETTINGS_HINT_ACKNOWLEDGED_COLUMN IN (0, 1))",
        )
        onCheckpoint(AndroidPlatformStateV11MigrationCheckpoint.AcknowledgementAdded)
        db.version = QUICK_SETTINGS_DATABASE_VERSION
        validateV11(db, legacyV11CanonicalSQL(canonicalSchemaSQL))
        onCheckpoint(AndroidPlatformStateV11MigrationCheckpoint.Validated)
    }

    /** Additive only: existing authority, preferences, history and pins are untouched. */
    fun migrateV11ToV12(db: SQLiteDatabase, canonicalSchemaSQL: String) {
        requireMigrationTransaction(db, "v11 to v12")
        validateV11(db, legacyV11CanonicalSQL(canonicalSchemaSQL))
        val definitions = canonicalDefinitions(canonicalSchemaSQL)
        (setOf(HOST_GC_WITNESS_TABLE) + HOST_GC_WITNESS_TRIGGERS).forEach {
            db.execSQL(definitions.getValue(it).sql)
        }
        db.version = V12_DATABASE_VERSION
        validateV12(db, legacyV12CanonicalSQL(canonicalSchemaSQL))
    }

    /** Adds an empty UI checkpoint to older preferences without replacing their state. */
    fun migrateV12ToV13(db: SQLiteDatabase, canonicalSchemaSQL: String) {
        requireMigrationTransaction(db, "v12 to v13")
        validateV12(db, legacyV12CanonicalSQL(canonicalSchemaSQL))
        db.execSQL("ALTER TABLE platform_preferences ADD COLUMN $PROFILE_INTRODUCTION_SHA256_DEFINITION")
        db.version = PROFILE_INTRODUCTION_DATABASE_VERSION
        validateV13(db, canonicalSchemaSQL)
    }

    fun migrateV13ToV14(db: SQLiteDatabase, canonicalSchemaSQL: String) {
        requireMigrationTransaction(db, "v13 to v14")
        validateV13(db, canonicalSchemaSQL)
        db.execSQL("ALTER TABLE platform_preferences ADD COLUMN $STARTUP_SELF_TEST_DISABLED_DEFINITION")
        db.version = STARTUP_SELF_TEST_DATABASE_VERSION
        validate(db, canonicalSchemaSQL)
    }

    internal fun legacyV13CanonicalSQLForTest(canonicalSchemaSQL: String): String =
        legacyV13CanonicalSQL(canonicalSchemaSQL)

    internal fun legacyV12CanonicalSQLForTest(canonicalSchemaSQL: String): String =
        legacyV12CanonicalSQL(canonicalSchemaSQL)

    internal fun legacyV11CanonicalSQLForTest(canonicalSchemaSQL: String): String =
        legacyV11CanonicalSQL(canonicalSchemaSQL)

    internal fun legacyV1CanonicalSQLForTest(canonicalSchemaSQL: String): String =
        legacyV1CanonicalSQL(canonicalSchemaSQL)

    internal fun legacyV2CanonicalSQLForTest(canonicalSchemaSQL: String): String =
        legacyV2CanonicalSQL(canonicalSchemaSQL)

    internal fun legacyV3CanonicalSQLForTest(canonicalSchemaSQL: String): String =
        legacyV3CanonicalSQL(canonicalSchemaSQL)

    internal fun legacyV4CanonicalSQLForTest(canonicalSchemaSQL: String): String =
        legacyV4CanonicalSQL(canonicalSchemaSQL)

    internal fun legacyV5CanonicalSQLForTest(canonicalSchemaSQL: String): String =
        legacyV5CanonicalSQL(canonicalSchemaSQL)

    internal fun legacyV6CanonicalSQLForTest(canonicalSchemaSQL: String): String =
        legacyV6CanonicalSQL(canonicalSchemaSQL)

    internal fun legacyV7CanonicalSQLForTest(canonicalSchemaSQL: String): String =
        legacyV7CanonicalSQL(canonicalSchemaSQL)

    internal fun legacyV8CanonicalSQLForTest(canonicalSchemaSQL: String): String =
        legacyV8CanonicalSQL(canonicalSchemaSQL)

    internal fun legacyV9CanonicalSQLForTest(canonicalSchemaSQL: String): String =
        legacyV9CanonicalSQL(canonicalSchemaSQL)

    internal fun legacyV10CanonicalSQLForTest(canonicalSchemaSQL: String): String =
        legacyV10CanonicalSQL(canonicalSchemaSQL)

    /**
     * Column-name checks alone accept a same-name counterfeit table with weaker types, keys, FKs,
     * CHECKs, indexes, or triggers. Compare every application sqlite_master definition with the
     * bundled canonical asset so any semantic DDL drift fails closed on open.
     */
    private fun requireCanonicalDefinitions(
        db: SQLiteDatabase,
        canonicalSchemaSQL: String,
        expectedInventory: Set<String>,
    ) {
        val expected = canonicalDefinitions(canonicalSchemaSQL)
        if (expected.keys != expectedInventory) {
            schemaFailure("platform-state canonical definition inventory is invalid")
        }
        val actual = db.rawQuery(
            "SELECT type, name, sql FROM sqlite_master WHERE sql IS NOT NULL ORDER BY name",
            null,
        ).use { cursor ->
            buildMap {
                while (cursor.moveToNext()) {
                    val name = cursor.getString(1)
                    if (name in expected) {
                        put(name, CanonicalDefinition(cursor.getString(0), canonicalSQL(cursor.getString(2))))
                    }
                }
            }
        }
        if (actual != expected) {
            val mismatched = (expected.keys + actual.keys).filter { expected[it] != actual[it] }.sorted()
            schemaFailure("platform-state canonical DDL mismatch: $mismatched")
        }
    }

    fun configuration(db: SQLiteDatabase): AndroidPlatformStateSqliteConfiguration =
        AndroidPlatformStateSqliteConfiguration(
            journalMode = scalarString(db, "PRAGMA journal_mode").lowercase(),
            synchronous = scalarLong(db, "PRAGMA synchronous").toInt(),
            foreignKeysEnabled = scalarLong(db, "PRAGMA foreign_keys") == 1L,
        )

    private fun validateCardinality(
        db: SQLiteDatabase,
        enforceHistoryFloors: Boolean = true,
        enforceHostCardinalityWitness: Boolean = true,
		enforceRoutingPolicyHandoff: Boolean = true,
    ) {
        val meta = count(db, "platform_meta")
        val preferences = count(db, "platform_preferences")
        val sessions = count(db, "tunnel_session")
        val artifacts = count(db, "tunnel_artifacts")
        val permissions = count(db, "vpn_permission_requests")
        val commands = count(db, "host_commands")
        val effectManifests = count(db, "host_command_effect_manifests")
        val effects = count(db, "host_command_effects")
        val artifactLifecycleStates = count(db, "artifact_lifecycle_state")
        val artifactLifecycleReferences = count(db, "artifact_lifecycle_references")
        val lifecycleOwnership = count(db, "host_lifecycle_ownership")
        val corruptSnapshots = count(db, "corrupt_tunnel_snapshot")
        val nativeRuntimeStates = count(db, "native_runtime_state")
        val nativeRuntimeReceipts = count(db, "native_runtime_receipts")
        val routingPolicyHandoffs = if (enforceRoutingPolicyHandoff) {
            count(db, ROUTING_POLICY_HANDOFF_TABLE)
        } else {
            0L
        }
        if (
            meta !in 0L..1L || preferences !in 0L..1L || sessions !in 0L..1L ||
            artifacts !in 0L..16L || permissions !in 0L..128L || commands !in 0L..256L ||
            effectManifests !in 0L..256L || effects !in 0L..2048L ||
            artifactLifecycleStates !in 0L..1L || artifactLifecycleReferences !in 0L..512L ||
            lifecycleOwnership !in 0L..1L ||
            corruptSnapshots !in 0L..1L || nativeRuntimeStates !in 0L..1L ||
            nativeRuntimeReceipts !in 0L..MAX_NATIVE_RUNTIME_RECEIPTS
			|| routingPolicyHandoffs !in 0L..1L
        ) {
            schemaFailure("platform-state row cardinality is invalid")
        }
        if (enforceHostCardinalityWitness) {
            val witness = db.rawQuery(
                "SELECT command_count, effect_count, mutation_revision, sealed_revision " +
                    "FROM host_history_cardinality " +
                    "WHERE singleton = 1",
                null,
            ).use { cursor ->
                if (!cursor.moveToFirst() || cursor.columnCount != 4) {
                    schemaFailure("platform-state Host cardinality witness is missing")
                }
                val value = HostHistoryWitness(
                    commandCount = cursor.getLong(0),
                    effectCount = cursor.getLong(1),
                    mutationRevision = cursor.getLong(2),
                    sealedRevision = cursor.getLong(3),
                )
                if (cursor.moveToNext()) {
                    schemaFailure("platform-state Host cardinality witness is duplicated")
                }
                value
            }
            if (
                witness.commandCount != commands || witness.effectCount != effects ||
                witness.mutationRevision != witness.sealedRevision
            ) {
                schemaFailure("platform-state Host cardinality witness differs from durable rows")
            }
        }
        val artifactBytes = scalarLong(
            db,
            "SELECT COALESCE(sum(size_bytes), 0) FROM tunnel_artifacts",
        )
        if (artifactBytes !in 0L..MAX_ARTIFACT_TOTAL_BYTES) {
            schemaFailure("platform-state artifact byte capacity is invalid")
        }
        val dependentRows = preferences + sessions + artifacts + permissions + commands +
            effectManifests + effects + artifactLifecycleStates + artifactLifecycleReferences +
            lifecycleOwnership + corruptSnapshots + nativeRuntimeStates + nativeRuntimeReceipts +
            routingPolicyHandoffs
        if (meta == 0L && dependentRows != 0L) {
            schemaFailure("uninstalled platform-state database contains dependent rows")
        }
        if (
            meta == 1L &&
            (artifactLifecycleStates != 1L ||
                lifecycleOwnership != 1L ||
                effectManifests != commands ||
                (enforceRoutingPolicyHandoff && routingPolicyHandoffs != preferences))
        ) {
            schemaFailure("installed platform-state database has an incomplete durable aggregate")
        }
        if (enforceHistoryFloors) {
            val historyAtOrBelowFloor = scalarLong(
                db,
                """
                SELECT
                    (SELECT count(*) FROM host_commands AS command, platform_meta AS meta
                     WHERE meta.singleton = 1
                       AND command.created_unix_ms <= meta.dedupe_floor_unix_ms) +
                    (SELECT count(*) FROM host_command_effects AS effect, platform_meta AS meta
                     WHERE meta.singleton = 1
                       AND effect.created_unix_ms <= meta.effect_history_floor_unix_ms)
                """.trimIndent(),
            )
            if (historyAtOrBelowFloor != 0L) {
                schemaFailure("platform-state retains Host history at or below its durable floor")
            }
        }
        val manifestMismatches = scalarLong(
            db,
            """
            SELECT count(*) FROM host_command_effect_manifests AS manifest
            WHERE manifest.effect_count != (
                SELECT count(*) FROM host_command_effects AS effect
                WHERE effect.command_logical_id = manifest.command_logical_id
            ) OR manifest.last_ordinal != COALESCE((
                SELECT max(effect.command_ordinal) FROM host_command_effects AS effect
                WHERE effect.command_logical_id = manifest.command_logical_id
            ), 0)
            """.trimIndent(),
        )
        if (manifestMismatches != 0L) {
            schemaFailure("platform-state effect manifest differs from retained effect history")
        }
        if (sessions != 0L && corruptSnapshots != 0L) {
            schemaFailure("tunnel session and corrupt snapshot are both present")
        }
        val orphanArtifacts = scalarLong(
            db,
            """
            SELECT count(*) FROM tunnel_artifacts AS artifact
            WHERE NOT EXISTS (
                SELECT 1 FROM tunnel_session AS session
                WHERE session.desired_artifact_sha256 = artifact.sha256
                   OR session.applied_artifact_sha256 = artifact.sha256
            ) AND NOT EXISTS (
                SELECT 1 FROM host_command_effects AS effect
                WHERE effect.desired_artifact_content_sha256 = artifact.sha256
                   OR effect.applied_artifact_content_sha256 = artifact.sha256
            ) AND NOT EXISTS (
                SELECT 1 FROM artifact_lifecycle_references AS lifecycle
                WHERE lifecycle.content_sha256 = artifact.sha256
            )
            """.trimIndent(),
        )
        if (orphanArtifacts != 0L) schemaFailure("platform-state database contains orphan artifacts")

        val invalidOpenNativeReceipts = scalarLong(
            db,
            """
            SELECT count(*) FROM native_runtime_receipts AS receipt
            WHERE receipt.phase IN ('registered', 'dispatching') AND NOT EXISTS (
                SELECT 1 FROM host_command_effects AS effect
                WHERE effect.effect_id = receipt.effect_id
                  AND effect.kind = receipt.kind
                  AND effect.attempt = receipt.attempt
                  AND effect.state = 'claimed'
                  AND effect.lease_owner = 'android-durable-host:' || receipt.process_epoch
            )
            """.trimIndent(),
        )
        if (invalidOpenNativeReceipts != 0L) {
            schemaFailure("platform-state database contains an unowned open native receipt")
        }
        val openNativeReceipts = scalarLong(
            db,
            "SELECT count(*) FROM native_runtime_receipts " +
                "WHERE phase IN ('registered', 'dispatching')",
        )
        if (openNativeReceipts !in 0L..1L) {
            schemaFailure("platform-state database contains multiple open native receipts")
        }
        val invalidRegisteredNativeReceipt = scalarLong(
            db,
            """
            SELECT count(*) FROM native_runtime_receipts AS receipt
            WHERE receipt.phase = 'registered' AND NOT EXISTS (
                SELECT 1 FROM native_runtime_state AS runtime
                WHERE runtime.process_epoch = receipt.process_epoch
                  AND runtime.service_generation = receipt.service_generation
                  AND runtime.lifecycle = 'foreground_ready'
                  AND runtime.resource_revision = receipt.resource_revision
                  AND runtime.resource_revision % 2 = 0
                  AND runtime.active_effect_id IS NULL
            )
            """.trimIndent(),
        )
        if (invalidRegisteredNativeReceipt != 0L) {
            schemaFailure("platform-state registered native receipt has no stable Service fence")
        }
        val invalidActiveNativeReceipt = scalarLong(
            db,
            """
            SELECT count(*) FROM native_runtime_state AS runtime
            WHERE runtime.active_effect_id IS NOT NULL AND NOT EXISTS (
                SELECT 1 FROM native_runtime_receipts AS receipt
                WHERE receipt.effect_id = runtime.active_effect_id
                  AND receipt.attempt = runtime.active_attempt
                  AND receipt.claim_fingerprint = runtime.active_claim_fingerprint
                  AND receipt.kind = runtime.active_kind
                  AND receipt.process_epoch = runtime.active_process_epoch
                  AND receipt.service_generation = runtime.active_service_generation
                  AND receipt.phase = 'dispatching'
                  AND receipt.resource_revision = runtime.resource_revision
            )
            """.trimIndent(),
        )
        if (invalidActiveNativeReceipt != 0L) {
            schemaFailure("platform-state native runtime mutation has no exact dispatch receipt")
        }
    }

    private fun validateV1(db: SQLiteDatabase, legacySchemaSQL: String) {
        if (db.version != LEGACY_DATABASE_VERSION) {
            schemaFailure("unsupported platform-state migration source version ${db.version}")
        }
        val legacyTables = v6Tables.filterNotTo(linkedSetOf()) { it.startsWith("native_runtime_") }
        val v1Triggers = legacyTriggers.filterNotTo(linkedSetOf()) { it.startsWith("native_runtime_") }
        val legacyIndexes = indexes.filterNotTo(linkedSetOf()) { it.startsWith("native_runtime_") }
        requireExactObjects(db, "table", legacyTables, allowed = setOf("android_metadata"))
        requireExactObjects(db, "trigger", v1Triggers)
        requireExactObjects(db, "index", legacyIndexes, allowSqliteInternal = true)
        requireCanonicalDefinitions(
            db,
            legacySchemaSQL,
            legacyTables + v1Triggers + legacyIndexes,
        )
        requireExactColumns(
            db,
            legacyExpectedColumns
                .filterKeys { !it.startsWith("native_runtime_") }
                .mapValues { (table, columns) ->
                    if (table == "host_command_effects") {
                        columns - "last_proof_native_runtime_fence_fingerprint"
                    } else {
                        columns
                    }
                },
        )
        val quickCheck = scalarString(db, "PRAGMA quick_check(1)")
        if (quickCheck != "ok") schemaFailure("platform-state v1 quick_check failed: $quickCheck")
        db.rawQuery("PRAGMA foreign_key_check", null).use { cursor ->
            if (cursor.moveToFirst()) schemaFailure("platform-state v1 foreign key check failed")
        }
        validateLegacyCardinality(db)
    }

    private fun validateV2(db: SQLiteDatabase, legacySchemaSQL: String) {
        if (db.version != V2_DATABASE_VERSION) {
            schemaFailure("unsupported platform-state v2 migration source version ${db.version}")
        }
        requireExactObjects(db, "table", v6Tables, allowed = setOf("android_metadata"))
        requireExactObjects(db, "trigger", legacyTriggers)
        requireExactObjects(db, "index", indexes, allowSqliteInternal = true)
        requireCanonicalDefinitions(db, legacySchemaSQL, legacyInventory)
        requireExactColumns(db, legacyExpectedColumns)
        val quickCheck = scalarString(db, "PRAGMA quick_check(1)")
        if (quickCheck != "ok") schemaFailure("platform-state v2 quick_check failed: $quickCheck")
        db.rawQuery("PRAGMA foreign_key_check", null).use { cursor ->
            if (cursor.moveToFirst()) schemaFailure("platform-state v2 foreign key check failed")
        }
        validateCardinality(
            db,
            enforceHistoryFloors = false,
            enforceHostCardinalityWitness = false,
			enforceRoutingPolicyHandoff = false,
        )
    }

    private fun validateV3(db: SQLiteDatabase, legacySchemaSQL: String) {
        if (db.version != V3_DATABASE_VERSION) {
            schemaFailure("unsupported platform-state v3 migration source version ${db.version}")
        }
        requireExactObjects(db, "table", v6Tables, allowed = setOf("android_metadata"))
        requireExactObjects(db, "trigger", legacyTriggers)
        requireExactObjects(db, "index", indexes, allowSqliteInternal = true)
        requireCanonicalDefinitions(db, legacySchemaSQL, legacyInventory)
        requireExactColumns(db, legacyExpectedColumns)
        val quickCheck = scalarString(db, "PRAGMA quick_check(1)")
        if (quickCheck != "ok") schemaFailure("platform-state v3 quick_check failed: $quickCheck")
        db.rawQuery("PRAGMA foreign_key_check", null).use { cursor ->
            if (cursor.moveToFirst()) schemaFailure("platform-state v3 foreign key check failed")
        }
        validateCardinality(
            db,
            enforceHistoryFloors = false,
            enforceHostCardinalityWitness = false,
			enforceRoutingPolicyHandoff = false,
        )
    }

    private fun validateV4(db: SQLiteDatabase, legacySchemaSQL: String) {
        if (db.version != V4_DATABASE_VERSION) {
            schemaFailure("unsupported platform-state v4 migration source version ${db.version}")
        }
        requireExactObjects(db, "table", v6Tables, allowed = setOf("android_metadata"))
        requireExactObjects(db, "trigger", legacyTriggers)
        requireExactObjects(db, "index", indexes, allowSqliteInternal = true)
        requireCanonicalDefinitions(db, legacySchemaSQL, legacyInventory)
        requireExactColumns(db, legacyExpectedColumns)
        val quickCheck = scalarString(db, "PRAGMA quick_check(1)")
        if (quickCheck != "ok") schemaFailure("platform-state v4 quick_check failed: $quickCheck")
        db.rawQuery("PRAGMA foreign_key_check", null).use { cursor ->
            if (cursor.moveToFirst()) schemaFailure("platform-state v4 foreign key check failed")
        }
        validateCardinality(
            db,
            enforceHistoryFloors = false,
            enforceHostCardinalityWitness = false,
			enforceRoutingPolicyHandoff = false,
        )
    }

    private fun validateV5(db: SQLiteDatabase, legacySchemaSQL: String) {
        if (db.version != V5_DATABASE_VERSION) {
            schemaFailure("unsupported platform-state v5 migration source version ${db.version}")
        }
        requireExactObjects(db, "table", v6Tables, allowed = setOf("android_metadata"))
        requireExactObjects(db, "trigger", v6Triggers)
        requireExactObjects(db, "index", indexes, allowSqliteInternal = true)
        requireCanonicalDefinitions(db, legacySchemaSQL, v6Inventory)
        requireExactColumns(db, v6ExpectedColumns)
        val quickCheck = scalarString(db, "PRAGMA quick_check(1)")
        if (quickCheck != "ok") schemaFailure("platform-state v5 quick_check failed: $quickCheck")
        db.rawQuery("PRAGMA foreign_key_check", null).use { cursor ->
            if (cursor.moveToFirst()) schemaFailure("platform-state v5 foreign key check failed")
        }
        validateCardinality(
			db,
			enforceHostCardinalityWitness = false,
			enforceRoutingPolicyHandoff = false,
		)
    }

    private fun validateV6(db: SQLiteDatabase, legacySchemaSQL: String) {
        if (db.version != V6_DATABASE_VERSION) {
            schemaFailure("unsupported platform-state v6 migration source version ${db.version}")
        }
        requireExactObjects(db, "table", v6Tables, allowed = setOf("android_metadata"))
        requireExactObjects(db, "trigger", v6Triggers)
        requireExactObjects(db, "index", indexes, allowSqliteInternal = true)
        requireCanonicalDefinitions(db, legacySchemaSQL, v6Inventory)
        requireExactColumns(db, v6ExpectedColumns)
        val quickCheck = scalarString(db, "PRAGMA quick_check(1)")
        if (quickCheck != "ok") schemaFailure("platform-state v6 quick_check failed: $quickCheck")
        db.rawQuery("PRAGMA foreign_key_check", null).use { cursor ->
            if (cursor.moveToFirst()) schemaFailure("platform-state v6 foreign key check failed")
        }
        validateCardinality(
			db,
			enforceHostCardinalityWitness = false,
			enforceRoutingPolicyHandoff = false,
		)
    }

    private fun validateV7(db: SQLiteDatabase, legacySchemaSQL: String) {
        if (db.version != V7_DATABASE_VERSION) {
            schemaFailure("unsupported platform-state v7 migration source version ${db.version}")
        }
        requireExactObjects(db, "table", v9Tables, allowed = setOf("android_metadata"))
        requireExactObjects(db, "trigger", v11Triggers)
        requireExactObjects(db, "index", indexes, allowSqliteInternal = true)
        requireCanonicalDefinitions(db, legacySchemaSQL, v9Tables + v11Triggers + indexes)
        requireExactColumns(db, v9ExpectedColumns)
        val quickCheck = scalarString(db, "PRAGMA quick_check(1)")
        if (quickCheck != "ok") schemaFailure("platform-state v7 quick_check failed: $quickCheck")
        db.rawQuery("PRAGMA foreign_key_check", null).use { cursor ->
            if (cursor.moveToFirst()) schemaFailure("platform-state v7 foreign key check failed")
        }
        validateCardinality(db, enforceRoutingPolicyHandoff = false)
    }

    private fun validateV8(db: SQLiteDatabase, legacySchemaSQL: String) {
        if (db.version != V8_DATABASE_VERSION) {
            schemaFailure("unsupported platform-state v8 migration source version ${db.version}")
        }
        requireExactObjects(db, "table", v9Tables, allowed = setOf("android_metadata"))
        requireExactObjects(db, "trigger", v11Triggers)
        requireExactObjects(db, "index", indexes, allowSqliteInternal = true)
        requireCanonicalDefinitions(db, legacySchemaSQL, v9Tables + v11Triggers + indexes)
        requireExactColumns(db, v9ExpectedColumns)
        val quickCheck = scalarString(db, "PRAGMA quick_check(1)")
        if (quickCheck != "ok") schemaFailure("platform-state v8 quick_check failed: $quickCheck")
        db.rawQuery("PRAGMA foreign_key_check", null).use { cursor ->
            if (cursor.moveToFirst()) schemaFailure("platform-state v8 foreign key check failed")
        }
        validateCardinality(db, enforceRoutingPolicyHandoff = false)
    }

    private fun validateV9(db: SQLiteDatabase, legacySchemaSQL: String) {
        if (db.version != V9_DATABASE_VERSION) {
            schemaFailure("unsupported platform-state v9 migration source version ${db.version}")
        }
        requireExactObjects(db, "table", v9Tables, allowed = setOf("android_metadata"))
        requireExactObjects(db, "trigger", v11Triggers)
        requireExactObjects(db, "index", indexes, allowSqliteInternal = true)
        requireCanonicalDefinitions(db, legacySchemaSQL, v9Tables + v11Triggers + indexes)
        requireExactColumns(db, v9ExpectedColumns)
        val quickCheck = scalarString(db, "PRAGMA quick_check(1)")
        if (quickCheck != "ok") schemaFailure("platform-state v9 quick_check failed: $quickCheck")
        db.rawQuery("PRAGMA foreign_key_check", null).use { cursor ->
            if (cursor.moveToFirst()) schemaFailure("platform-state v9 foreign key check failed")
        }
        validateCardinality(db, enforceRoutingPolicyHandoff = false)
    }

    private fun validateV10(db: SQLiteDatabase, legacySchemaSQL: String) {
        if (db.version != V10_DATABASE_VERSION) {
            schemaFailure("unsupported platform-state v10 migration source version ${db.version}")
        }
        requireExactObjects(db, "table", v11Tables, allowed = setOf("android_metadata"))
        requireExactObjects(db, "trigger", v11Triggers)
        requireExactObjects(db, "index", indexes, allowSqliteInternal = true)
        requireCanonicalDefinitions(db, legacySchemaSQL, v11Tables + v11Triggers + indexes)
        requireExactColumns(db, v10ExpectedColumns)
        val quickCheck = scalarString(db, "PRAGMA quick_check(1)")
        if (quickCheck != "ok") schemaFailure("platform-state v10 quick_check failed: $quickCheck")
        db.rawQuery("PRAGMA foreign_key_check", null).use { cursor ->
            if (cursor.moveToFirst()) schemaFailure("platform-state v10 foreign key check failed")
        }
        validateCardinality(db)
    }

    private fun validateV11(db: SQLiteDatabase, legacySchemaSQL: String) {
        if (db.version != QUICK_SETTINGS_DATABASE_VERSION) schemaFailure("unsupported v11 migration source")
        requireExactObjects(db, "table", v11Tables, allowed = setOf("android_metadata"))
        requireExactObjects(db, "trigger", v11Triggers)
        requireExactObjects(db, "index", indexes, allowSqliteInternal = true)
        requireCanonicalDefinitions(db, legacySchemaSQL, v11Tables + v11Triggers + indexes)
        requireExactColumns(db, v11ExpectedColumns)
        if (scalarString(db, "PRAGMA quick_check(1)") != "ok") schemaFailure("v11 quick_check failed")
        db.rawQuery("PRAGMA foreign_key_check", null).use {
            if (it.moveToFirst()) schemaFailure("v11 foreign key check failed")
        }
        validateCardinality(db)
    }

    private fun validateV13(db: SQLiteDatabase, canonicalSchemaSQL: String) =
        validateCurrentInventory(db, legacyV13CanonicalSQL(canonicalSchemaSQL),
            PROFILE_INTRODUCTION_DATABASE_VERSION, v13ExpectedColumns)

    private fun validateV12(db: SQLiteDatabase, legacySchemaSQL: String) =
        validateCurrentInventory(db, legacySchemaSQL, V12_DATABASE_VERSION, v12ExpectedColumns)

    private fun validateLegacyCardinality(db: SQLiteDatabase) {
        val singletonTables = listOf(
            "platform_meta",
            "platform_preferences",
            "tunnel_session",
            "artifact_lifecycle_state",
            "host_lifecycle_ownership",
            "corrupt_tunnel_snapshot",
        )
        if (singletonTables.any { table -> count(db, table) !in 0L..1L }) {
            schemaFailure("platform-state v1 singleton cardinality is invalid")
        }
        if (
            count(db, "tunnel_artifacts") !in 0L..16L ||
            count(db, "vpn_permission_requests") !in 0L..128L ||
            count(db, "host_commands") !in 0L..256L ||
            count(db, "host_command_effect_manifests") !in 0L..256L ||
            count(db, "host_command_effects") !in 0L..2048L ||
            count(db, "artifact_lifecycle_references") !in 0L..512L
        ) {
            schemaFailure("platform-state v1 row cardinality is invalid")
        }
        val meta = count(db, "platform_meta")
        val commands = count(db, "host_commands")
        val manifests = count(db, "host_command_effect_manifests")
        val lifecycleStates = count(db, "artifact_lifecycle_state")
        val ownership = count(db, "host_lifecycle_ownership")
        val dependentRows = singletonTables.filterNot { it == "platform_meta" }.sumOf { count(db, it) } +
            count(db, "tunnel_artifacts") + count(db, "vpn_permission_requests") + commands +
            manifests + count(db, "host_command_effects") +
            count(db, "artifact_lifecycle_references")
        if (meta == 0L && dependentRows != 0L) {
            schemaFailure("uninstalled platform-state v1 database contains dependent rows")
        }
        if (meta == 1L && (lifecycleStates != 1L || ownership != 1L || manifests != commands)) {
            schemaFailure("installed platform-state v1 database has an incomplete aggregate")
        }
        val artifactBytes = scalarLong(
            db,
            "SELECT COALESCE(sum(size_bytes), 0) FROM tunnel_artifacts",
        )
        if (artifactBytes !in 0L..MAX_ARTIFACT_TOTAL_BYTES) {
            schemaFailure("platform-state v1 artifact byte capacity is invalid")
        }
        val manifestMismatches = scalarLong(
            db,
            """
            SELECT count(*) FROM host_command_effect_manifests AS manifest
            WHERE manifest.effect_count != (
                SELECT count(*) FROM host_command_effects AS effect
                WHERE effect.command_logical_id = manifest.command_logical_id
            ) OR manifest.last_ordinal != COALESCE((
                SELECT max(effect.command_ordinal) FROM host_command_effects AS effect
                WHERE effect.command_logical_id = manifest.command_logical_id
            ), 0)
            """.trimIndent(),
        )
        if (manifestMismatches != 0L) {
            schemaFailure("platform-state v1 effect manifest differs from retained history")
        }
        if (count(db, "tunnel_session") != 0L && count(db, "corrupt_tunnel_snapshot") != 0L) {
            schemaFailure("platform-state v1 session and corrupt snapshot coexist")
        }
        val orphanArtifacts = scalarLong(
            db,
            """
            SELECT count(*) FROM tunnel_artifacts AS artifact
            WHERE NOT EXISTS (
                SELECT 1 FROM tunnel_session AS session
                WHERE session.desired_artifact_sha256 = artifact.sha256
                   OR session.applied_artifact_sha256 = artifact.sha256
            ) AND NOT EXISTS (
                SELECT 1 FROM host_command_effects AS effect
                WHERE effect.desired_artifact_content_sha256 = artifact.sha256
                   OR effect.applied_artifact_content_sha256 = artifact.sha256
            ) AND NOT EXISTS (
                SELECT 1 FROM artifact_lifecycle_references AS lifecycle
                WHERE lifecycle.content_sha256 = artifact.sha256
            )
            """.trimIndent(),
        )
        if (orphanArtifacts != 0L) {
            schemaFailure("platform-state v1 database contains orphan artifacts")
        }
    }

    private fun requireExactColumns(
        db: SQLiteDatabase,
        expected: Map<String, Set<String>>,
    ) {
        expected.forEach { (table, columns) ->
            val actual = db.rawQuery("PRAGMA table_info($table)", null).use { cursor ->
                val nameIndex = cursor.getColumnIndexOrThrow("name")
                buildSet {
                    while (cursor.moveToNext()) add(cursor.getString(nameIndex))
                }
            }
            if (actual != columns) {
                schemaFailure("platform-state table $table has unexpected columns: $actual")
            }
        }
    }

    private fun tableColumnsInOrder(db: SQLiteDatabase, table: String): List<String> =
        db.rawQuery("PRAGMA table_info($table)", null).use { cursor ->
            val nameIndex = cursor.getColumnIndexOrThrow("name")
            buildList {
                while (cursor.moveToNext()) add(cursor.getString(nameIndex))
            }
        }

    private fun createCanonicalObjects(
        db: SQLiteDatabase,
        definitions: Map<String, CanonicalDefinition>,
        names: List<String>,
    ) {
        names.forEach { name -> db.execSQL(definitions.getValue(name).sql) }
    }

    private fun restoreStagedTable(
        db: SQLiteDatabase,
        table: String,
        columns: List<String>,
        stagingPrefix: String = "netpilot_v3",
    ) {
        val projection = columns.joinToString(", ")
        db.execSQL(
            "INSERT INTO $table ($projection) " +
                "SELECT $projection FROM temp.${stagingPrefix}_$table",
        )
    }

    private fun canonicalDefinitions(sql: String): Map<String, CanonicalDefinition> =
        statements(sql).mapNotNull { statement ->
            val normalized = canonicalSQL(statement)
            if (normalized == CANONICAL_HOST_CARDINALITY_SEED_SQL) {
                null
            } else {
                val match = DEFINITION_HEADER.matchEntire(statement)
                    ?: schemaFailure("platform-state schema contains an unsupported definition")
                val type = match.groupValues[1].lowercase()
                val name = match.groupValues[2]
                name to CanonicalDefinition(type, normalized)
            }
        }.toMap()

    private fun legacyV1CanonicalSQL(canonicalSchemaSQL: String): String {
        val v2Definitions = canonicalDefinitions(legacyV2CanonicalSQL(canonicalSchemaSQL))
        val legacyNames = legacyInventory.filterNot { it.startsWith("native_runtime_") }
        return legacyNames.map { name ->
            var sql = v2Definitions.getValue(name).sql
            if (name == "host_command_effects") sql = legacyHostEffectsSQL(sql)
            "$sql;"
        }.joinToString("\n")
    }

    private fun legacyV2CanonicalSQL(canonicalSchemaSQL: String): String {
        val definitions = canonicalDefinitions(legacyV3CanonicalSQL(canonicalSchemaSQL))
        return legacyInventory.map { name ->
            val sql = definitions.getValue(name).sql.let { current ->
                if (name == "tunnel_session") legacyRuntimeVersionOrderSQL(current) else current
            }
            "$sql;"
        }.joinToString("\n")
    }

    private fun legacyV3CanonicalSQL(canonicalSchemaSQL: String): String {
        val definitions = canonicalDefinitions(legacyV4CanonicalSQL(canonicalSchemaSQL))
        return legacyInventory.map { name ->
            val sql = when (name) {
                "host_commands", "host_command_effects" ->
                    legacyRestoreOperationSQL(definitions.getValue(name).sql)
                "native_runtime_state_transition_guard" ->
                    legacyRetiredAbandonmentTransitionSQL(definitions.getValue(name).sql)
                else -> definitions.getValue(name).sql
            }
            "$sql;"
        }.joinToString("\n")
    }

    private fun legacyV4CanonicalSQL(canonicalSchemaSQL: String): String {
        val definitions = canonicalDefinitions(legacyV5CanonicalSQL(canonicalSchemaSQL))
        return legacyInventory.map { name ->
            val current = definitions.getValue(name).sql
            val sql = if (name == "platform_meta") legacyHistoryFloorSQL(current) else current
            "$sql;"
        }.joinToString("\n")
    }

    private fun legacyV5CanonicalSQL(canonicalSchemaSQL: String): String {
        val definitions = canonicalDefinitions(legacyV6CanonicalSQL(canonicalSchemaSQL))
        return v6Inventory.map { name ->
            val current = definitions.getValue(name).sql
            val sql = when (name) {
                "host_commands", "host_command_effects" ->
                    legacySnapshotOperationSQL(current)
                "host_command_effect_manifests" ->
                    legacySnapshotManifestOperationSQL(current)
                else -> current
            }
            "$sql;"
        }.joinToString("\n")
    }

    private fun legacyV6CanonicalSQL(canonicalSchemaSQL: String): String {
        val definitions = canonicalDefinitions(legacyV7CanonicalSQL(canonicalSchemaSQL))
        return v6Inventory.map { name ->
            val sql = when (name) {
                "host_commands_capacity" -> LEGACY_HOST_COMMANDS_CAPACITY_SQL
                "host_command_effects_capacity" -> LEGACY_HOST_COMMAND_EFFECTS_CAPACITY_SQL
                else -> definitions.getValue(name).sql
            }
            "$sql;"
        }.joinToString("\n")
    }

    private fun legacyV7CanonicalSQL(canonicalSchemaSQL: String): String {
        val definitions = canonicalDefinitions(legacyV8CanonicalSQL(canonicalSchemaSQL))
        val objects = (v9Tables + v11Triggers + indexes).map { name ->
            val current = definitions.getValue(name).sql
            val sql = if (name == "native_runtime_receipts_claim_guard") {
                legacyOwnerFreeStopClaimGuardSQL(current)
            } else {
                current
            }
            "$sql;"
        }.joinToString("\n")
        return "$objects\n$CANONICAL_HOST_CARDINALITY_SEED_SQL;"
    }

    private fun legacyV8CanonicalSQL(canonicalSchemaSQL: String): String {
		val definitions = canonicalDefinitions(legacyV9CanonicalSQL(canonicalSchemaSQL))
		val objects = (v9Tables + v11Triggers + indexes).map { name ->
            val current = definitions.getValue(name).sql
            val sql = if (name == "native_runtime_receipts_claim_guard") {
                legacySameProcessOwnerFreeStopClaimGuardSQL(current)
            } else {
                current
            }
            "$sql;"
        }.joinToString("\n")
		return "$objects\n$CANONICAL_HOST_CARDINALITY_SEED_SQL;"
    }

    private fun legacyV9CanonicalSQL(canonicalSchemaSQL: String): String {
        val definitions = canonicalDefinitions(legacyV10CanonicalSQL(canonicalSchemaSQL))
        val objects = (v9Tables + v11Triggers + indexes).map { name ->
            "${definitions.getValue(name).sql};"
        }.joinToString("\n")
        return "$objects\n$CANONICAL_HOST_CARDINALITY_SEED_SQL;"
    }

    private fun legacyV10CanonicalSQL(canonicalSchemaSQL: String): String {
        val definitions = canonicalDefinitions(legacyV11CanonicalSQL(canonicalSchemaSQL))
        val objects = (v11Tables + v11Triggers + indexes).map { name ->
            val current = definitions.getValue(name).sql
            val sql = if (name == "platform_preferences") {
                legacyQuickSettingsPreferencesSQL(current)
            } else {
                current
            }
            "$sql;"
        }.joinToString("\n")
        return "$objects\n$CANONICAL_HOST_CARDINALITY_SEED_SQL;"
    }

    private fun legacyV11CanonicalSQL(canonicalSchemaSQL: String): String {
        val definitions = canonicalDefinitions(legacyV12CanonicalSQL(canonicalSchemaSQL))
        val objects = (v11Tables + v11Triggers + indexes).joinToString("\n") {
            "${definitions.getValue(it).sql};"
        }
        return "$objects\n$CANONICAL_HOST_CARDINALITY_SEED_SQL;"
    }

    private fun legacyV12CanonicalSQL(canonicalSchemaSQL: String): String =
        withoutPreference(legacyV13CanonicalSQL(canonicalSchemaSQL), PROFILE_INTRODUCTION_SHA256_DEFINITION)

    private fun legacyV13CanonicalSQL(canonicalSchemaSQL: String): String =
        withoutPreference(canonicalSchemaSQL, STARTUP_SELF_TEST_DISABLED_DEFINITION)

    private fun withoutPreference(canonicalSchemaSQL: String, column: String): String {
        val definitions = canonicalDefinitions(canonicalSchemaSQL)
        val preferences = definitions.getValue("platform_preferences").sql
        val fragment = canonicalSQL(", $column")
        if (Regex(Regex.escape(fragment)).findAll(preferences).count() != 1) {
            schemaFailure("platform-state canonical preference column is invalid")
        }
        val objects = definitions.entries.joinToString("\n") { (name, definition) ->
            val sql = if (name == "platform_preferences") {
                preferences.replace(fragment, "")
            } else {
                definition.sql
            }
            "$sql;"
        }
        return "$objects\n$CANONICAL_HOST_CARDINALITY_SEED_SQL;"
    }

    private fun legacyQuickSettingsPreferencesSQL(current: String): String {
        val fragment = canonicalSQL(
            ", $QUICK_SETTINGS_HINT_ACKNOWLEDGED_COLUMN INTEGER NOT NULL DEFAULT 0 " +
                "CHECK ($QUICK_SETTINGS_HINT_ACKNOWLEDGED_COLUMN IN (0, 1))",
        )
        if (Regex(Regex.escape(fragment)).findAll(current).count() != 1) {
            schemaFailure("platform-state canonical Quick Settings acknowledgement column is invalid")
        }
        return current.replace(fragment, "")
    }

    private fun legacySameProcessOwnerFreeStopClaimGuardSQL(current: String): String {
        val currentFragment = canonicalSQL(
            """
            WHERE runtime.singleton = 1
              AND runtime.lifecycle = 'detached'
            """.trimIndent(),
        )
        val legacyFragment = canonicalSQL(
            """
            WHERE runtime.singleton = 1
              AND runtime.process_epoch = NEW.process_epoch
              AND runtime.lifecycle = 'detached'
            """.trimIndent(),
        )
        if (Regex(Regex.escape(currentFragment)).findAll(current).count() != 1) {
            schemaFailure("platform-state canonical cross-process Stop claim guard is invalid")
        }
        return current.replace(currentFragment, legacyFragment)
    }

    private fun legacyOwnerFreeStopClaimGuardSQL(current: String): String {
        val widened = canonicalSQL(
            """
            (
                effect.state = 'claimed' AND (
                    effect.lease_until_unix_ms <= NEW.recorded_unix_ms OR
                    (
                        effect.lease_until_unix_ms > NEW.recorded_unix_ms AND
                        NEW.kind = 'stop_native_tunnel' AND
                        EXISTS (
                            SELECT 1 FROM native_runtime_state AS runtime
                            WHERE runtime.singleton = 1
                              AND runtime.process_epoch = NEW.process_epoch
                              AND runtime.lifecycle = 'detached'
                              AND runtime.service_generation IS NULL
                              AND runtime.active_effect_id IS NULL
                              AND runtime.observed_token IS NULL
                              AND runtime.detail IS NULL
                              AND runtime.resource_revision % 2 = 0
                              AND runtime.resource_revision + 2 = NEW.resource_revision
                              AND runtime.updated_unix_ms <= NEW.recorded_unix_ms
                        )
                    )
                )
            )
            """.trimIndent(),
        )
        val legacy = canonicalSQL(
            "(effect.state = 'claimed' AND " +
                "effect.lease_until_unix_ms <= NEW.recorded_unix_ms)",
        )
        if (Regex(Regex.escape(widened)).findAll(current).count() != 1) {
            schemaFailure("platform-state canonical owner-free Stop claim guard is invalid")
        }
        return current.replace(widened, legacy)
    }

    private fun legacySnapshotOperationSQL(current: String): String {
        val addition = ", 'INTERNAL_RECONCILE_CORE_RUNTIME_SNAPSHOT'"
        if (Regex(Regex.escape(addition)).findAll(current).count() != 1) {
            schemaFailure("platform-state canonical snapshot operation constraint is invalid")
        }
        return current.replace(addition, "")
    }

    private fun legacySnapshotManifestOperationSQL(current: String): String {
        val constrained = "command_operation TEXT NOT NULL CHECK ( command_operation IN ( " +
            "'OPERATION_UPDATE_UI_PREFERENCES', 'OPERATION_APPLY_TUNNEL_PREFERENCES', " +
            "'OPERATION_START_TUNNEL', 'OPERATION_STOP_TUNNEL', " +
            "'OPERATION_RECOVER_TUNNEL_SESSION', 'INTERNAL_RECONCILE_CORE_RUNTIME_MUTATION', " +
            "'INTERNAL_RECONCILE_CORE_RUNTIME_SNAPSHOT', 'INTERNAL_RESTORE_NATIVE_RUNTIME' ) )"
        if (Regex(Regex.escape(constrained)).findAll(current).count() != 1) {
            schemaFailure("platform-state canonical snapshot manifest constraint is invalid")
        }
        return current.replace(constrained, "command_operation TEXT NOT NULL")
    }

    private fun legacyHistoryFloorSQL(current: String): String {
        val addition = " , effect_history_floor_unix_ms INTEGER NOT NULL DEFAULT 0 " +
            "CHECK (effect_history_floor_unix_ms >= 0)"
        if (Regex(Regex.escape(addition)).findAll(current).count() != 1) {
            schemaFailure("platform-state canonical effect history floor column is invalid")
        }
        return current.replace(addition, " ")
    }

    private fun legacyRestoreOperationSQL(current: String): String {
        val addition = ", 'INTERNAL_RESTORE_NATIVE_RUNTIME'"
        if (Regex(Regex.escape(addition)).findAll(current).count() != 1) {
            schemaFailure("platform-state canonical Host restore operation constraint is invalid")
        }
        return current.replace(addition, "")
    }

    private fun legacyRetiredAbandonmentTransitionSQL(current: String): String {
        val addition = " OR (OLD.lifecycle = 'retired' AND OLD.service_generation IS NOT NULL AND " +
            "OLD.active_effect_id IS NULL AND OLD.observed_token IS NULL AND " +
            "NEW.lifecycle = 'detached' AND NEW.service_generation IS NULL AND " +
            "NEW.active_effect_id IS NULL AND NEW.observed_token IS NULL AND " +
            "NEW.detail IS NULL AND NEW.resource_revision = OLD.resource_revision + 2 AND " +
            "NEW.resource_revision % 2 = 0)"
        if (Regex(Regex.escape(addition)).findAll(current).count() != 1) {
            schemaFailure("platform-state canonical retired abandonment transition is invalid")
        }
        val detachedAttach = "OLD.lifecycle = 'detached' AND NEW.lifecycle = 'attached'"
        if (Regex(Regex.escape(detachedAttach)).findAll(current).count() != 1) {
            schemaFailure("platform-state canonical detached attach transition is invalid")
        }
        return current
            .replace(addition, "")
            .replace(
                detachedAttach,
                "OLD.lifecycle IN ('detached', 'retired') AND NEW.lifecycle = 'attached'",
            )
    }

    private fun legacyRuntimeVersionOrderSQL(current: String): String {
        val pendingEquality = "runtime_applied_generation <= runtime_target_generation"
        val activeFailureEquality = " OR (phase <> 'stopped' AND " +
            "runtime_applied_lineage = runtime_target_lineage AND " +
            "runtime_applied_generation = runtime_target_generation)"
        if (
            Regex(Regex.escape(pendingEquality)).findAll(current).count() != 1 ||
            Regex(Regex.escape(activeFailureEquality)).findAll(current).count() != 1
        ) {
            schemaFailure("platform-state canonical tunnel runtime constraint is invalid")
        }
        return current
            .replace(pendingEquality, "runtime_applied_generation < runtime_target_generation")
            .replace(activeFailureEquality, "")
    }

    private fun requireMigrationTransaction(db: SQLiteDatabase, transition: String) {
        if (!db.inTransaction()) {
            schemaFailure("platform-state $transition migration requires an outer transaction")
        }
    }

    private fun legacyHostEffectsSQL(current: String): String = current
        .replace(
            ", last_proof_native_runtime_fence_fingerprint TEXT CHECK ( " +
                "last_proof_native_runtime_fence_fingerprint IS NULL OR ( " +
                "length(last_proof_native_runtime_fence_fingerprint) = 71 AND " +
                "substr(last_proof_native_runtime_fence_fingerprint, 1, 7) = 'sha256:' AND " +
                "substr(last_proof_native_runtime_fence_fingerprint, 8) NOT GLOB '*[^0-9a-f]*' ) )",
            "",
        )
        .replace("'not_applied', 'runtime_lost', 'cancelled'", "'not_applied', 'cancelled'")
        .replace(", 'runtime_recovery_owner_absent'", "")
        .replace(
            "last_proof_detail IS NULL AND last_proof_native_runtime_fence_fingerprint IS NULL",
            "last_proof_detail IS NULL",
        )
        .replace(
            " OR (last_proof_outcome = 'runtime_lost' AND last_proof_detail IS NOT NULL)",
            "",
        )
        .replace("last_proof_outcome IN ('not_applied', 'runtime_lost')", "last_proof_outcome = 'not_applied'")
        .replace(
            "last_proof_native_owner_observation IN ( 'previous_owner_retained' )",
            "last_proof_native_owner_observation IS 'previous_owner_retained'",
        )
        .replace(
            "last_proof_native_owner_observation IN ( 'failed_desired_owner_retained' )",
            "last_proof_native_owner_observation IS 'failed_desired_owner_retained'",
        )
        .replace(
            ", CHECK ( last_proof_native_runtime_fence_fingerprint IS NULL OR " +
                "(last_proof_id IS NOT NULL AND kind IN ( 'start_native_tunnel', " +
                "'reload_native_tunnel', 'rollback_native_tunnel', 'stop_native_tunnel', " +
                "'cleanup_superseded_tunnel' ) AND last_proof_outcome IN ( 'succeeded', " +
                "'failed_terminal', 'not_applied', 'runtime_lost' )) )",
            "",
        )

    private fun canonicalObjectOrder(name: String): Int = when {
        name == "native_runtime_receipts" -> 0
        name.startsWith("native_runtime_receipts_") && name.endsWith("index") -> 1
        name.startsWith("native_runtime_receipts_") -> 2
        name == "native_runtime_state" -> 3
        else -> 4
    }

    private fun requireExactObjects(
        db: SQLiteDatabase,
        type: String,
        expected: Set<String>,
        allowed: Set<String> = emptySet(),
        allowSqliteInternal: Boolean = false,
    ) {
        val actual = db.rawQuery(
            "SELECT name FROM sqlite_master WHERE type = ? ORDER BY name",
            arrayOf(type),
        ).use { cursor ->
            buildSet {
                while (cursor.moveToNext()) {
                    val name = cursor.getString(0)
                    if (!(allowSqliteInternal && name.startsWith("sqlite_autoindex_"))) add(name)
                }
            }
        }
        if (actual - allowed != expected) {
            schemaFailure("platform-state $type inventory is invalid: $actual")
        }
    }

    private fun statements(sql: String): List<String> {
        val result = mutableListOf<String>()
        val current = StringBuilder()
        var trigger = false
        fun flush() {
            val statement = current.toString().trim().removeSuffix(";").trim()
            if (statement.isNotEmpty()) result += statement
            current.setLength(0)
            trigger = false
        }
        sql.lineSequence().forEach { sourceLine ->
            val line = sourceLine.substringBefore("--").trimEnd()
            if (line.isBlank()) return@forEach
            if (current.isNotEmpty()) current.append('\n')
            current.append(line)
            if (current.toString().trimStart().startsWith("CREATE TRIGGER", ignoreCase = true)) {
                trigger = true
            }
            if (
                (trigger && line.trim().endsWith("END;", ignoreCase = true)) ||
                (!trigger && line.trim().endsWith(';'))
            ) {
                flush()
            }
        }
        if (current.isNotBlank()) schemaFailure("platform-state schema has an unterminated statement")
        return result
    }

    private fun canonicalSQL(sql: String): String = sql
        .trim()
        .removeSuffix(";")
        .trim()
        .replace(WHITESPACE, " ")

    private fun count(db: SQLiteDatabase, table: String): Long =
        scalarLong(db, "SELECT count(*) FROM $table")

    private fun scalarLong(db: SQLiteDatabase, sql: String): Long = db.rawQuery(sql, null).use { cursor ->
        if (!cursor.moveToFirst() || cursor.columnCount != 1) schemaFailure("query did not return one scalar: $sql")
        cursor.getLong(0)
    }

    private fun scalarString(db: SQLiteDatabase, sql: String): String = db.rawQuery(sql, null).use { cursor ->
        if (!cursor.moveToFirst() || cursor.columnCount != 1) schemaFailure("query did not return one scalar: $sql")
        cursor.getString(0)
    }

    private fun schemaFailure(message: String): Nothing =
        throw AndroidPlatformStateStoreCorruptException(message)

    private data class CanonicalDefinition(
        val type: String,
        val sql: String,
    )

    private data class HostHistoryWitness(
        val commandCount: Long,
        val effectCount: Long,
        val mutationRevision: Long,
        val sealedRevision: Long,
    )

    private val DEFINITION_HEADER = Regex(
        "(?is)^CREATE\\s+(?:UNIQUE\\s+)?(TABLE|TRIGGER|INDEX)\\s+" +
            "([A-Za-z_][A-Za-z0-9_]*)\\s+.*$",
    )
    private val WHITESPACE = Regex("\\s+")
    private const val MAX_ARTIFACT_TOTAL_BYTES = 64L * 1024 * 1024
    private const val MAX_NATIVE_RUNTIME_RECEIPTS = 4096L
    private const val LEGACY_DATABASE_VERSION = 1
    private const val V2_DATABASE_VERSION = 2
    private const val V3_DATABASE_VERSION = 3
    private const val V4_DATABASE_VERSION = 4
    private const val V5_DATABASE_VERSION = 5
    private const val V6_DATABASE_VERSION = 6
    private const val V7_DATABASE_VERSION = 7
    private const val V8_DATABASE_VERSION = 8
	private const val V9_DATABASE_VERSION = 9
    private const val V10_DATABASE_VERSION = 10
    private const val V12_DATABASE_VERSION = 12
    private const val QUICK_SETTINGS_HINT_ACKNOWLEDGED_COLUMN =
        "quick_settings_hint_acknowledged"
    private const val STARTUP_SELF_TEST_DISABLED_COLUMN = "startup_self_test_disabled"
    private const val STARTUP_SELF_TEST_DISABLED_DEFINITION =
        "$STARTUP_SELF_TEST_DISABLED_COLUMN INTEGER NOT NULL DEFAULT 0 " +
            "CHECK ($STARTUP_SELF_TEST_DISABLED_COLUMN IN (0, 1))"
    private const val PROFILE_INTRODUCTION_SHA256_COLUMN = "profile_introduction_sha256"
    private const val PROFILE_INTRODUCTION_SHA256_DEFINITION =
        "$PROFILE_INTRODUCTION_SHA256_COLUMN TEXT NOT NULL DEFAULT '' " +
            "CHECK ($PROFILE_INTRODUCTION_SHA256_COLUMN = '' OR " +
            "(length(CAST($PROFILE_INTRODUCTION_SHA256_COLUMN AS BLOB)) = 64 " +
            "AND $PROFILE_INTRODUCTION_SHA256_COLUMN NOT GLOB '*[^0-9a-f]*'))"
    private const val HOST_HISTORY_CARDINALITY_TABLE = "host_history_cardinality"
	private const val ROUTING_POLICY_HANDOFF_TABLE = "routing_policy_handoff"
    private val CANONICAL_HOST_CARDINALITY_SEED_SQL = canonicalSQL(
        """
        INSERT INTO host_history_cardinality(
            singleton, command_count, effect_count, mutation_revision, sealed_revision
        )
        VALUES (1, 0, 0, 0, 0)
        """.trimIndent(),
    )
    private val LEGACY_HOST_COMMANDS_CAPACITY_SQL = canonicalSQL(
        """
        CREATE TRIGGER host_commands_capacity
        BEFORE INSERT ON host_commands
        WHEN (SELECT count(*) FROM host_commands) >= 256
        BEGIN
            SELECT RAISE(ABORT, 'host command capacity exceeded');
        END
        """.trimIndent(),
    )
    private val LEGACY_HOST_COMMAND_EFFECTS_CAPACITY_SQL = canonicalSQL(
        """
        CREATE TRIGGER host_command_effects_capacity
        BEFORE INSERT ON host_command_effects
        WHEN (SELECT count(*) FROM host_command_effects) >= 2048
        BEGIN
            SELECT RAISE(ABORT, 'host command effect capacity exceeded');
        END
        """.trimIndent(),
    )
}

internal enum class AndroidPlatformStateV4MigrationCheckpoint {
    RowsStaged,
    ObjectsRebuilt,
    Validated,
}

internal enum class AndroidPlatformStateV5MigrationCheckpoint {
    FloorAdded,
    GuardsInstalled,
    Validated,
}

internal enum class AndroidPlatformStateV6MigrationCheckpoint {
    RowsStaged,
    ObjectsRebuilt,
    Validated,
}

internal enum class AndroidPlatformStateV7MigrationCheckpoint {
    CardinalitySeeded,
    GuardsReplaced,
    Validated,
}

internal enum class AndroidPlatformStateV8MigrationCheckpoint {
    ClaimGuardReplaced,
    Validated,
}

internal enum class AndroidPlatformStateV9MigrationCheckpoint {
    ClaimGuardReplaced,
    Validated,
}

internal enum class AndroidPlatformStateV10MigrationCheckpoint {
	TableInstalled,
	LegacyWitnessSeeded,
	Validated,
}

internal enum class AndroidPlatformStateV11MigrationCheckpoint {
    AcknowledgementAdded,
    Validated,
}

internal data class AndroidPlatformStateSqliteConfiguration(
    val journalMode: String,
    /** SQLite value 2 is FULL. */
    val synchronous: Int,
    val foreignKeysEnabled: Boolean,
) {
    val productionReady: Boolean
        get() = journalMode == "wal" && synchronous == SQLITE_SYNCHRONOUS_FULL && foreignKeysEnabled

    companion object {
        const val SQLITE_SYNCHRONOUS_FULL = 2
    }
}
