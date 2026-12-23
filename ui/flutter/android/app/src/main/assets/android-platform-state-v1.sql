CREATE TABLE platform_meta (
    singleton INTEGER NOT NULL PRIMARY KEY CHECK (singleton = 1),
    schema_version INTEGER NOT NULL CHECK (schema_version = 1),
    host_lineage TEXT NOT NULL
        CHECK (
            length(host_lineage) = 35 AND
            substr(host_lineage, 1, 3) = 'h1:' AND
            substr(host_lineage, 4) NOT GLOB '*[^0-9a-f]*'
        ),
    host_generation INTEGER NOT NULL CHECK (host_generation > 0),
    dedupe_floor_unix_ms INTEGER NOT NULL CHECK (dedupe_floor_unix_ms >= 0)
, effect_history_floor_unix_ms INTEGER NOT NULL DEFAULT 0
        CHECK (effect_history_floor_unix_ms >= 0));

-- Physical row-count witness used by the bounded Host journal. The singleton is updated only by
-- canonical INSERT/DELETE triggers in the same transaction as the affected Host row. This keeps
-- capacity admission O(1) per row instead of rescanning a growing WITHOUT ROWID table.
CREATE TABLE host_history_cardinality (
    singleton INTEGER NOT NULL PRIMARY KEY CHECK (singleton = 1),
    command_count INTEGER NOT NULL
        CHECK (typeof(command_count) = 'integer' AND command_count BETWEEN 0 AND 256),
    effect_count INTEGER NOT NULL
        CHECK (typeof(effect_count) = 'integer' AND effect_count BETWEEN 0 AND 2048),
    mutation_revision INTEGER NOT NULL
        CHECK (typeof(mutation_revision) = 'integer' AND mutation_revision >= 0),
    sealed_revision INTEGER NOT NULL
        CHECK (typeof(sealed_revision) = 'integer' AND sealed_revision >= 0)
) WITHOUT ROWID;

INSERT INTO host_history_cardinality(
    singleton, command_count, effect_count, mutation_revision, sealed_revision
)
VALUES (1, 0, 0, 0, 0);

CREATE TABLE platform_preferences (
    singleton INTEGER NOT NULL PRIMARY KEY CHECK (singleton = 1),
    language_tag TEXT NOT NULL
        CHECK (length(language_tag) BETWEEN 1 AND 64 AND trim(language_tag) <> ''),
    smart_routing INTEGER NOT NULL CHECK (smart_routing IN (0, 1)),
    generation INTEGER NOT NULL CHECK (generation > 0),
    quick_settings_hint_acknowledged INTEGER NOT NULL DEFAULT 0
        CHECK (quick_settings_hint_acknowledged IN (0, 1)),
    profile_introduction_sha256 TEXT NOT NULL DEFAULT ''
        CHECK (profile_introduction_sha256 = '' OR (length(CAST(profile_introduction_sha256 AS BLOB)) = 64 AND profile_introduction_sha256 NOT GLOB '*[^0-9a-f]*')),
    startup_self_test_disabled INTEGER NOT NULL DEFAULT 0
        CHECK (startup_self_test_disabled IN (0, 1)),
    FOREIGN KEY (singleton) REFERENCES platform_meta(singleton) ON DELETE CASCADE
);

CREATE TABLE routing_policy_handoff (
    singleton INTEGER PRIMARY KEY CHECK (singleton = 1),
    state TEXT NOT NULL CHECK (
        state IN ('legacy', 'core_committed_host_pending', 'complete')
    ),
    legacy_smart_routing INTEGER NOT NULL CHECK (legacy_smart_routing IN (0, 1)),
    legacy_preferences_generation INTEGER NOT NULL CHECK (legacy_preferences_generation > 0),
    legacy_host_lineage TEXT NOT NULL CHECK (
        length(legacy_host_lineage) = 35 AND
        substr(legacy_host_lineage, 1, 3) = 'h1:' AND
        substr(legacy_host_lineage, 4) NOT GLOB '*[^0-9a-f]*'
    ),
    legacy_host_generation INTEGER NOT NULL CHECK (legacy_host_generation > 0),
    core_mutation_logical_id TEXT,
    core_state_lineage TEXT,
    core_state_generation INTEGER,
    adoption_witness_sha256 TEXT,
    CHECK (
        (state = 'legacy' AND adoption_witness_sha256 IS NULL AND (
            (core_mutation_logical_id IS NULL AND
             core_state_lineage IS NULL AND
             core_state_generation IS NULL) OR
            (core_mutation_logical_id IS NOT NULL AND
             core_state_lineage IS NOT NULL AND
             core_state_generation > 0 AND
             length(core_state_lineage) = 35 AND
             substr(core_state_lineage, 1, 3) = 's1:' AND
             substr(core_state_lineage, 4) NOT GLOB '*[^0-9a-f]*')
        )) OR
        (state IN ('core_committed_host_pending', 'complete') AND
         core_mutation_logical_id IS NOT NULL AND
         core_state_lineage IS NOT NULL AND
         core_state_generation > 0 AND
         length(core_state_lineage) = 35 AND
         substr(core_state_lineage, 1, 3) = 's1:' AND
         substr(core_state_lineage, 4) NOT GLOB '*[^0-9a-f]*' AND
         length(adoption_witness_sha256) = 71 AND
         substr(adoption_witness_sha256, 1, 7) = 'sha256:' AND
         substr(adoption_witness_sha256, 8) NOT GLOB '*[^0-9a-f]*')
    ),
    FOREIGN KEY (singleton) REFERENCES platform_meta(singleton) ON DELETE CASCADE
);

CREATE TABLE tunnel_artifacts (
    sha256 TEXT NOT NULL PRIMARY KEY
        CHECK (length(sha256) = 64 AND sha256 NOT GLOB '*[^0-9a-f]*'),
    size_bytes INTEGER NOT NULL CHECK (size_bytes BETWEEN 1 AND 4194304),
    config BLOB NOT NULL CHECK (length(config) = size_bytes),
    UNIQUE (sha256, size_bytes)
) WITHOUT ROWID;

CREATE TRIGGER tunnel_artifacts_immutable
BEFORE UPDATE ON tunnel_artifacts
BEGIN
    SELECT RAISE(ABORT, 'tunnel artifacts are immutable');
END;

CREATE TRIGGER tunnel_artifacts_capacity
BEFORE INSERT ON tunnel_artifacts
WHEN (
    (SELECT count(*) FROM tunnel_artifacts) >= 16 OR
    COALESCE((SELECT sum(size_bytes) FROM tunnel_artifacts), 0) + NEW.size_bytes > 67108864
)
BEGIN
    SELECT RAISE(ABORT, 'tunnel artifact capacity exceeded');
END;

CREATE TABLE tunnel_session (
    singleton INTEGER NOT NULL PRIMARY KEY CHECK (singleton = 1),
    phase TEXT NOT NULL CHECK (phase IN ('pending_permission', 'active', 'stopped')),
    token TEXT NOT NULL
        CHECK (length(token) = 64 AND token NOT GLOB '*[^0-9a-f]*'),
    generation INTEGER NOT NULL CHECK (generation > 0),
    revision INTEGER NOT NULL CHECK (revision > 0),
    desired_artifact_sha256 TEXT,
    applied_artifact_sha256 TEXT,
    config_core_lineage TEXT,
    config_core_generation INTEGER,
    profile_id TEXT,
    smart_routing INTEGER CHECK (smart_routing IS NULL OR smart_routing IN (0, 1)),
    clash_port INTEGER CHECK (clash_port IS NULL OR clash_port BETWEEN 0 AND 65535),
    updated_unix_ms INTEGER NOT NULL CHECK (updated_unix_ms > 0),
    runtime_apply_state TEXT NOT NULL
        CHECK (runtime_apply_state IN ('not_required', 'pending', 'applied', 'failed')),
    runtime_target_lineage TEXT,
    runtime_target_generation INTEGER,
    runtime_applied_lineage TEXT,
    runtime_applied_generation INTEGER,
    runtime_error TEXT NOT NULL CHECK (length(runtime_error) <= 512),
    runtime_recovery_required INTEGER NOT NULL CHECK (runtime_recovery_required IN (0, 1)),
    UNIQUE (token, generation),
    FOREIGN KEY (singleton) REFERENCES platform_meta(singleton) ON DELETE CASCADE,
    FOREIGN KEY (desired_artifact_sha256) REFERENCES tunnel_artifacts(sha256) ON DELETE RESTRICT,
    FOREIGN KEY (applied_artifact_sha256) REFERENCES tunnel_artifacts(sha256) ON DELETE RESTRICT,
    CHECK ((config_core_lineage IS NULL) = (config_core_generation IS NULL)),
    CHECK ((runtime_target_lineage IS NULL) = (runtime_target_generation IS NULL)),
    CHECK ((runtime_applied_lineage IS NULL) = (runtime_applied_generation IS NULL)),
    CHECK (config_core_generation IS NULL OR config_core_generation > 0),
    CHECK (runtime_target_generation IS NULL OR runtime_target_generation > 0),
    CHECK (runtime_applied_generation IS NULL OR runtime_applied_generation > 0),
    CHECK (
        (phase = 'stopped' AND desired_artifact_sha256 IS NULL AND config_core_lineage IS NULL AND
            profile_id IS NULL AND smart_routing IS NULL AND clash_port IS NULL) OR
        (phase <> 'stopped' AND desired_artifact_sha256 IS NOT NULL AND config_core_lineage IS NOT NULL AND
            profile_id IS NOT NULL AND length(profile_id) BETWEEN 1 AND 256 AND
            profile_id = trim(profile_id) AND
            smart_routing IS NOT NULL AND clash_port IS NOT NULL)
    ),
    CHECK (
        (runtime_apply_state = 'not_required' AND runtime_applied_lineage IS NULL AND
            runtime_error = '' AND runtime_recovery_required = 0) OR
        (runtime_apply_state = 'pending' AND runtime_target_lineage IS NOT NULL AND
            runtime_recovery_required = 0 AND
            (runtime_applied_lineage IS NULL OR
                (runtime_applied_lineage = runtime_target_lineage AND
                    runtime_applied_generation <= runtime_target_generation))) OR
        (runtime_apply_state = 'applied' AND runtime_target_lineage IS NOT NULL AND
            runtime_applied_lineage = runtime_target_lineage AND
            runtime_applied_generation = runtime_target_generation AND
            applied_artifact_sha256 = desired_artifact_sha256 AND
            runtime_error = '' AND runtime_recovery_required = 0) OR
        (runtime_apply_state = 'failed' AND runtime_target_lineage IS NOT NULL AND
            length(runtime_error) > 0 AND
            (runtime_applied_lineage IS NULL OR
                (runtime_applied_lineage = runtime_target_lineage AND
                    runtime_applied_generation < runtime_target_generation) OR
                (phase <> 'stopped' AND
                    runtime_applied_lineage = runtime_target_lineage AND
                    runtime_applied_generation = runtime_target_generation) OR
                (phase = 'stopped' AND runtime_recovery_required = 1 AND
                    runtime_applied_lineage = runtime_target_lineage AND
                    runtime_applied_generation = runtime_target_generation)))
    )
);

CREATE TABLE vpn_permission_requests (
    request_code INTEGER NOT NULL PRIMARY KEY CHECK (request_code BETWEEN 20480 AND 32767),
    session_token TEXT NOT NULL
        CHECK (length(session_token) = 64 AND session_token NOT GLOB '*[^0-9a-f]*'),
    session_generation INTEGER NOT NULL CHECK (session_generation > 0),
    result_granted INTEGER CHECK (result_granted IS NULL OR result_granted IN (0, 1)),
    requested_unix_ms INTEGER NOT NULL CHECK (requested_unix_ms > 0),
    UNIQUE (session_token, session_generation),
    FOREIGN KEY (session_token, session_generation)
        REFERENCES tunnel_session(token, generation) ON DELETE CASCADE
);

CREATE TABLE host_commands (
    logical_id TEXT NOT NULL PRIMARY KEY CHECK (length(logical_id) BETWEEN 1 AND 128),
    operation TEXT NOT NULL CHECK (
        operation IN (
            'OPERATION_UPDATE_UI_PREFERENCES',
            'OPERATION_APPLY_TUNNEL_PREFERENCES',
            'OPERATION_START_TUNNEL',
            'OPERATION_STOP_TUNNEL',
            'OPERATION_RECOVER_TUNNEL_SESSION',
            'INTERNAL_RECONCILE_CORE_RUNTIME_MUTATION',
            'INTERNAL_RECONCILE_CORE_RUNTIME_SNAPSHOT',
            'INTERNAL_RESTORE_NATIVE_RUNTIME'
        )
    ),
    payload_fingerprint TEXT NOT NULL
        CHECK (
            length(payload_fingerprint) = 71 AND
            substr(payload_fingerprint, 1, 7) = 'sha256:' AND
            substr(payload_fingerprint, 8) NOT GLOB '*[^0-9a-f]*'
        ),
    canonical_payload TEXT NOT NULL CHECK (length(CAST(canonical_payload AS BLOB)) <= 4096),
    phase TEXT NOT NULL CHECK (phase IN ('preparing', 'waiting_external', 'dispatched', 'settled')),
    state TEXT NOT NULL CHECK (
        state IN (
            'reserved', 'running', 'committed', 'rejected_terminal',
            'unknown', 'outcome_evicted', 'expired'
        )
    ),
    created_unix_ms INTEGER NOT NULL CHECK (created_unix_ms > 0),
    updated_unix_ms INTEGER NOT NULL CHECK (updated_unix_ms >= created_unix_ms),
    expires_unix_ms INTEGER NOT NULL CHECK (expires_unix_ms > created_unix_ms),
    terminal_unix_ms INTEGER,
    target_token TEXT,
    target_generation INTEGER,
    target_revision INTEGER,
    target_updated_unix_ms INTEGER,
    result_json TEXT CHECK (result_json IS NULL OR length(CAST(result_json AS BLOB)) <= 2048),
    error_code TEXT,
    error_message TEXT CHECK (error_message IS NULL OR length(CAST(error_message AS BLOB)) <= 2048),
    error_retryable INTEGER CHECK (error_retryable IS NULL OR error_retryable IN (0, 1)),
    UNIQUE (logical_id, operation, payload_fingerprint, created_unix_ms, expires_unix_ms),
    CHECK (
        (target_token IS NULL AND target_generation IS NULL AND target_revision IS NULL AND
            target_updated_unix_ms IS NULL) OR
        (target_token IS NOT NULL AND length(target_token) = 64 AND
            target_token NOT GLOB '*[^0-9a-f]*' AND target_generation IS NOT NULL AND
            target_generation > 0 AND target_revision IS NOT NULL AND target_revision > 0 AND
            target_updated_unix_ms IS NOT NULL AND target_updated_unix_ms > 0)
    ),
    CHECK (
        (error_code IS NULL AND error_message IS NULL AND error_retryable IS NULL) OR
        (error_code IS NOT NULL AND error_message IS NOT NULL AND error_retryable IS NOT NULL)
    ),
    CHECK (
        (phase = 'settled' AND terminal_unix_ms = updated_unix_ms) OR
        (phase <> 'settled' AND terminal_unix_ms IS NULL)
    )
) WITHOUT ROWID;

CREATE INDEX host_commands_created_index
    ON host_commands(created_unix_ms DESC, logical_id ASC);

CREATE INDEX host_commands_permission_owner_index
    ON host_commands(
        operation ASC,
        phase ASC,
        state ASC,
        target_token ASC,
        target_generation ASC,
        target_revision ASC,
        target_updated_unix_ms ASC
    );

CREATE TRIGGER host_commands_capacity
BEFORE INSERT ON host_commands
WHEN COALESCE(
    (SELECT command_count FROM host_history_cardinality WHERE singleton = 1),
    256
) >= 256
BEGIN
    SELECT RAISE(ABORT, 'host command capacity exceeded');
END;

CREATE TRIGGER host_commands_identity_insert_guard
BEFORE INSERT ON host_commands
WHEN EXISTS (
    SELECT 1 FROM host_commands WHERE logical_id = NEW.logical_id
)
BEGIN
    SELECT RAISE(ABORT, 'host command identity already exists');
END;

CREATE TRIGGER host_commands_identity_update_guard
BEFORE UPDATE OF logical_id ON host_commands
WHEN NEW.logical_id <> OLD.logical_id
BEGIN
    SELECT RAISE(ABORT, 'host command identity is immutable');
END;

CREATE TRIGGER host_commands_cardinality_insert
AFTER INSERT ON host_commands
BEGIN
    UPDATE host_history_cardinality
       SET command_count = command_count + 1,
           mutation_revision = CASE
               WHEN mutation_revision = 9223372036854775807 THEN 0
               ELSE mutation_revision + 1
           END
     WHERE singleton = 1 AND command_count < 256;
    SELECT RAISE(ABORT, 'host command cardinality advance failed')
    WHERE changes() <> 1;
END;

CREATE TRIGGER host_commands_cardinality_delete
AFTER DELETE ON host_commands
BEGIN
    UPDATE host_history_cardinality
       SET command_count = command_count - 1,
           mutation_revision = CASE
               WHEN mutation_revision = 9223372036854775807 THEN 0
               ELSE mutation_revision + 1
           END
     WHERE singleton = 1 AND command_count > 0;
    SELECT RAISE(ABORT, 'host command cardinality release failed')
    WHERE changes() <> 1;
END;

CREATE TRIGGER host_commands_mutation_update
AFTER UPDATE ON host_commands
BEGIN
    UPDATE host_history_cardinality
       SET mutation_revision = CASE
               WHEN mutation_revision = 9223372036854775807 THEN 0
               ELSE mutation_revision + 1
           END
     WHERE singleton = 1;
    SELECT RAISE(ABORT, 'host command mutation witness advance failed')
    WHERE changes() <> 1;
END;

CREATE TRIGGER permission_requests_capacity
BEFORE INSERT ON vpn_permission_requests
WHEN (SELECT count(*) FROM vpn_permission_requests) >= 128
BEGIN
    SELECT RAISE(ABORT, 'VPN permission request capacity exceeded');
END;

CREATE TABLE host_command_effects (
    effect_id TEXT NOT NULL PRIMARY KEY
        CHECK (
            length(effect_id) = 35 AND substr(effect_id, 1, 3) = 'e1:' AND
            substr(effect_id, 4) NOT GLOB '*[^0-9a-f]*'
        ),
    command_logical_id TEXT NOT NULL,
    command_ordinal INTEGER NOT NULL CHECK (command_ordinal > 0),
    command_operation TEXT NOT NULL CHECK (
        command_operation IN (
            'OPERATION_UPDATE_UI_PREFERENCES',
            'OPERATION_APPLY_TUNNEL_PREFERENCES',
            'OPERATION_START_TUNNEL',
            'OPERATION_STOP_TUNNEL',
            'OPERATION_RECOVER_TUNNEL_SESSION',
            'INTERNAL_RECONCILE_CORE_RUNTIME_MUTATION',
            'INTERNAL_RECONCILE_CORE_RUNTIME_SNAPSHOT',
            'INTERNAL_RESTORE_NATIVE_RUNTIME'
        )
    ),
    command_payload_fingerprint TEXT NOT NULL
        CHECK (
            length(command_payload_fingerprint) = 71 AND
            substr(command_payload_fingerprint, 1, 7) = 'sha256:' AND
            substr(command_payload_fingerprint, 8) NOT GLOB '*[^0-9a-f]*'
        ),
    command_created_unix_ms INTEGER NOT NULL CHECK (command_created_unix_ms > 0),
    command_expires_unix_ms INTEGER NOT NULL
        CHECK (command_expires_unix_ms > command_created_unix_ms),
    kind TEXT NOT NULL CHECK (
        kind IN (
            'prepare_start_artifact',
            'prepare_tunnel_preferences_artifact',
            'request_vpn_permission',
            'start_native_tunnel',
            'reload_native_tunnel',
            'rollback_native_tunnel',
            'stop_native_tunnel',
            'cleanup_superseded_tunnel',
            'publish_notification'
        )
    ),
    state TEXT NOT NULL CHECK (
        state IN ('ready', 'claimed', 'unknown', 'succeeded', 'failed_terminal', 'cancelled')
    ),
    attempt INTEGER NOT NULL CHECK (attempt >= 0),
    lease_owner TEXT,
    lease_until_unix_ms INTEGER,
    target_token TEXT,
    target_generation INTEGER,
    target_revision INTEGER,
    target_updated_unix_ms INTEGER,
    desired_token TEXT,
    desired_generation INTEGER,
    desired_revision INTEGER,
    desired_updated_unix_ms INTEGER,
    cleanup_token TEXT,
    cleanup_generation INTEGER,
    cleanup_revision INTEGER,
    cleanup_updated_unix_ms INTEGER,
    desired_artifact_sha256 TEXT,
    desired_artifact_size_bytes INTEGER,
    desired_artifact_source_lineage TEXT,
    desired_artifact_source_generation INTEGER,
    desired_artifact_smart_routing INTEGER,
    desired_artifact_content_sha256 TEXT,
    applied_artifact_sha256 TEXT,
    applied_artifact_size_bytes INTEGER,
    applied_artifact_source_lineage TEXT,
    applied_artifact_source_generation INTEGER,
    applied_artifact_smart_routing INTEGER,
    applied_artifact_content_sha256 TEXT,
    created_unix_ms INTEGER NOT NULL CHECK (created_unix_ms > 0),
    updated_unix_ms INTEGER NOT NULL CHECK (updated_unix_ms >= created_unix_ms),
    terminal_unix_ms INTEGER,
    detail TEXT CHECK (
        detail IS NULL OR (
            length(detail) BETWEEN 1 AND 512 AND detail = trim(detail)
        )
    ),
    last_proof_id TEXT CHECK (
        last_proof_id IS NULL OR (
            length(last_proof_id) = 35 AND substr(last_proof_id, 1, 3) = 'p1:' AND
            substr(last_proof_id, 4) NOT GLOB '*[^0-9a-f]*'
        )
    ),
    last_proof_outcome TEXT CHECK (
        last_proof_outcome IS NULL OR last_proof_outcome IN (
            'succeeded', 'failed_terminal', 'unknown', 'not_applied', 'runtime_lost', 'cancelled'
        )
    ),
    last_proof_observed_unix_ms INTEGER,
    last_proof_claim_fingerprint TEXT CHECK (
        last_proof_claim_fingerprint IS NULL OR (
            length(last_proof_claim_fingerprint) = 71 AND
            substr(last_proof_claim_fingerprint, 1, 7) = 'sha256:' AND
            substr(last_proof_claim_fingerprint, 8) NOT GLOB '*[^0-9a-f]*'
        )
    ),
    last_proof_external_witness TEXT CHECK (
        last_proof_external_witness IS NULL OR
            length(last_proof_external_witness) BETWEEN 1 AND 256
    ),
    last_proof_native_owner_observation TEXT CHECK (
        last_proof_native_owner_observation IS NULL OR
            last_proof_native_owner_observation IN (
                'desired_owner_not_applied',
                'previous_owner_retained',
                'failed_desired_owner_retained',
                'cleanup_owner_retained',
                'runtime_recovery_owner_absent'
            )
    ),
    last_proof_permission_result INTEGER CHECK (
        last_proof_permission_result IS NULL OR last_proof_permission_result IN (0, 1)
    ),
    last_proof_desired_artifact_sha256 TEXT,
    last_proof_desired_artifact_size_bytes INTEGER,
    last_proof_desired_artifact_source_lineage TEXT,
    last_proof_desired_artifact_source_generation INTEGER,
    last_proof_desired_artifact_smart_routing INTEGER,
    last_proof_cleanup_token TEXT,
    last_proof_cleanup_generation INTEGER,
    last_proof_cleanup_revision INTEGER,
    last_proof_cleanup_updated_unix_ms INTEGER,
    last_proof_detail TEXT CHECK (
        last_proof_detail IS NULL OR (
            length(last_proof_detail) BETWEEN 1 AND 512 AND
            last_proof_detail = trim(last_proof_detail)
        )
    ),
    last_proof_native_runtime_fence_fingerprint TEXT CHECK (
        last_proof_native_runtime_fence_fingerprint IS NULL OR (
            length(last_proof_native_runtime_fence_fingerprint) = 71 AND
            substr(last_proof_native_runtime_fence_fingerprint, 1, 7) = 'sha256:' AND
            substr(last_proof_native_runtime_fence_fingerprint, 8) NOT GLOB '*[^0-9a-f]*'
        )
    ),
    UNIQUE (command_logical_id, command_ordinal),
    UNIQUE (effect_id, command_logical_id),
    FOREIGN KEY (
        command_logical_id,
        command_operation,
        command_payload_fingerprint,
        command_created_unix_ms,
        command_expires_unix_ms
    ) REFERENCES host_commands(
        logical_id,
        operation,
        payload_fingerprint,
        created_unix_ms,
        expires_unix_ms
    ) ON UPDATE RESTRICT ON DELETE CASCADE,
    FOREIGN KEY (desired_artifact_content_sha256, desired_artifact_size_bytes)
        REFERENCES tunnel_artifacts(sha256, size_bytes) ON UPDATE RESTRICT ON DELETE RESTRICT,
    FOREIGN KEY (applied_artifact_content_sha256, applied_artifact_size_bytes)
        REFERENCES tunnel_artifacts(sha256, size_bytes) ON UPDATE RESTRICT ON DELETE RESTRICT,
    CHECK (
        (state = 'ready' AND lease_owner IS NULL AND lease_until_unix_ms IS NULL) OR
        (state <> 'ready' AND attempt > 0 AND lease_owner IS NOT NULL AND
            length(lease_owner) BETWEEN 1 AND 128 AND lease_until_unix_ms > 0)
    ),
    CHECK (state <> 'claimed' OR lease_until_unix_ms > updated_unix_ms),
    CHECK (
        (state IN ('ready', 'claimed') AND terminal_unix_ms IS NULL AND detail IS NULL) OR
        (state = 'unknown' AND terminal_unix_ms IS NULL AND detail IS NOT NULL) OR
        (state = 'succeeded' AND terminal_unix_ms = updated_unix_ms AND detail IS NULL) OR
        (state IN ('failed_terminal', 'cancelled') AND
            terminal_unix_ms = updated_unix_ms AND detail IS NOT NULL)
    ),
    CHECK (
        (target_token IS NULL AND target_generation IS NULL AND target_revision IS NULL AND
            target_updated_unix_ms IS NULL) OR
        (target_token IS NOT NULL AND length(target_token) = 64 AND
            target_token NOT GLOB '*[^0-9a-f]*' AND target_generation IS NOT NULL AND
            target_generation > 0 AND target_revision IS NOT NULL AND target_revision > 0 AND
            target_updated_unix_ms IS NOT NULL AND target_updated_unix_ms > 0)
    ),
    CHECK (
        (desired_token IS NULL AND desired_generation IS NULL AND desired_revision IS NULL AND
            desired_updated_unix_ms IS NULL) OR
        (desired_token IS NOT NULL AND length(desired_token) = 64 AND
            desired_token NOT GLOB '*[^0-9a-f]*' AND desired_generation IS NOT NULL AND
            desired_generation > 0 AND desired_revision IS NOT NULL AND desired_revision > 0 AND
            desired_updated_unix_ms IS NOT NULL AND desired_updated_unix_ms > 0)
    ),
    CHECK (
        (cleanup_token IS NULL AND cleanup_generation IS NULL AND cleanup_revision IS NULL AND
            cleanup_updated_unix_ms IS NULL) OR
        (cleanup_token IS NOT NULL AND length(cleanup_token) = 64 AND
            cleanup_token NOT GLOB '*[^0-9a-f]*' AND cleanup_generation IS NOT NULL AND
            cleanup_generation > 0 AND cleanup_revision IS NOT NULL AND cleanup_revision > 0 AND
            cleanup_updated_unix_ms IS NOT NULL AND cleanup_updated_unix_ms > 0)
    ),
    CHECK (
        (desired_artifact_sha256 IS NULL AND desired_artifact_size_bytes IS NULL AND
            desired_artifact_source_lineage IS NULL AND
            desired_artifact_source_generation IS NULL AND desired_artifact_smart_routing IS NULL AND
            desired_artifact_content_sha256 IS NULL) OR
        (desired_artifact_sha256 IS NOT NULL AND length(desired_artifact_sha256) = 64 AND
            desired_artifact_sha256 NOT GLOB '*[^0-9a-f]*' AND
            desired_artifact_size_bytes IS NOT NULL AND
            desired_artifact_size_bytes BETWEEN 1 AND 4194304 AND
            desired_artifact_source_lineage IS NOT NULL AND
            length(desired_artifact_source_lineage) = 35 AND
            substr(desired_artifact_source_lineage, 1, 3) = 's1:' AND
            substr(desired_artifact_source_lineage, 4) NOT GLOB '*[^0-9a-f]*' AND
            desired_artifact_source_generation IS NOT NULL AND
            desired_artifact_source_generation > 0 AND
            desired_artifact_smart_routing IS NOT NULL AND
            desired_artifact_smart_routing IN (0, 1) AND
            (desired_artifact_content_sha256 IS NULL OR
                desired_artifact_content_sha256 = desired_artifact_sha256))
    ),
    CHECK (
        (applied_artifact_sha256 IS NULL AND applied_artifact_size_bytes IS NULL AND
            applied_artifact_source_lineage IS NULL AND
            applied_artifact_source_generation IS NULL AND applied_artifact_smart_routing IS NULL AND
            applied_artifact_content_sha256 IS NULL) OR
        (applied_artifact_sha256 IS NOT NULL AND length(applied_artifact_sha256) = 64 AND
            applied_artifact_sha256 NOT GLOB '*[^0-9a-f]*' AND
            applied_artifact_size_bytes IS NOT NULL AND
            applied_artifact_size_bytes BETWEEN 1 AND 4194304 AND
            applied_artifact_source_lineage IS NOT NULL AND
            length(applied_artifact_source_lineage) = 35 AND
            substr(applied_artifact_source_lineage, 1, 3) = 's1:' AND
            substr(applied_artifact_source_lineage, 4) NOT GLOB '*[^0-9a-f]*' AND
            applied_artifact_source_generation IS NOT NULL AND
            applied_artifact_source_generation > 0 AND
            applied_artifact_smart_routing IS NOT NULL AND
            applied_artifact_smart_routing IN (0, 1) AND
            (applied_artifact_content_sha256 IS NULL OR
                applied_artifact_content_sha256 = applied_artifact_sha256))
    ),
    CHECK (
        state NOT IN ('succeeded', 'failed_terminal', 'cancelled') OR
            (desired_artifact_content_sha256 IS NULL AND
                applied_artifact_content_sha256 IS NULL)
    ),
    CHECK (
        (last_proof_id IS NULL AND last_proof_outcome IS NULL AND
            last_proof_observed_unix_ms IS NULL AND
            last_proof_claim_fingerprint IS NULL AND
            last_proof_external_witness IS NULL AND
            last_proof_native_owner_observation IS NULL AND
            last_proof_permission_result IS NULL AND
            last_proof_desired_artifact_sha256 IS NULL AND
            last_proof_desired_artifact_size_bytes IS NULL AND
            last_proof_desired_artifact_source_lineage IS NULL AND
            last_proof_desired_artifact_source_generation IS NULL AND
            last_proof_desired_artifact_smart_routing IS NULL AND
            last_proof_cleanup_token IS NULL AND last_proof_cleanup_generation IS NULL AND
            last_proof_cleanup_revision IS NULL AND last_proof_cleanup_updated_unix_ms IS NULL AND
            last_proof_detail IS NULL AND
            last_proof_native_runtime_fence_fingerprint IS NULL) OR
        (last_proof_id IS NOT NULL AND last_proof_outcome IS NOT NULL AND
            last_proof_observed_unix_ms IS NOT NULL AND last_proof_observed_unix_ms > 0 AND
            last_proof_observed_unix_ms <= updated_unix_ms AND
            last_proof_claim_fingerprint IS NOT NULL AND
            last_proof_external_witness IS NOT NULL AND
            (last_proof_native_owner_observation IS NULL OR
                last_proof_outcome = 'failed_terminal') AND
            (last_proof_permission_result IS NULL OR
                (kind = 'request_vpn_permission' AND last_proof_outcome = 'succeeded')))
    ),
    CHECK (
        (last_proof_desired_artifact_sha256 IS NULL AND
            last_proof_desired_artifact_size_bytes IS NULL AND
            last_proof_desired_artifact_source_lineage IS NULL AND
            last_proof_desired_artifact_source_generation IS NULL AND
            last_proof_desired_artifact_smart_routing IS NULL) OR
        (last_proof_desired_artifact_sha256 IS NOT NULL AND
            length(last_proof_desired_artifact_sha256) = 64 AND
            last_proof_desired_artifact_sha256 NOT GLOB '*[^0-9a-f]*' AND
            last_proof_desired_artifact_size_bytes IS NOT NULL AND
            last_proof_desired_artifact_size_bytes BETWEEN 1 AND 4194304 AND
            last_proof_desired_artifact_source_lineage IS NOT NULL AND
            length(last_proof_desired_artifact_source_lineage) = 35 AND
            substr(last_proof_desired_artifact_source_lineage, 1, 3) = 's1:' AND
            substr(last_proof_desired_artifact_source_lineage, 4) NOT GLOB '*[^0-9a-f]*' AND
            last_proof_desired_artifact_source_generation IS NOT NULL AND
            last_proof_desired_artifact_source_generation > 0 AND
            last_proof_desired_artifact_smart_routing IS NOT NULL AND
            last_proof_desired_artifact_smart_routing IN (0, 1))
    ),
    CHECK (
        (last_proof_outcome IS NULL AND last_proof_native_owner_observation IS NULL) OR
        (last_proof_outcome <> 'failed_terminal' AND
            last_proof_native_owner_observation IS NULL) OR
        (last_proof_outcome = 'failed_terminal' AND
            kind = 'start_native_tunnel' AND
            last_proof_native_owner_observation IS 'desired_owner_not_applied') OR
        (last_proof_outcome = 'failed_terminal' AND
            kind = 'reload_native_tunnel' AND
            last_proof_native_owner_observation IN (
                'previous_owner_retained', 'runtime_recovery_owner_absent'
            )) OR
        (last_proof_outcome = 'failed_terminal' AND
            kind = 'rollback_native_tunnel' AND
            last_proof_native_owner_observation IN (
                'failed_desired_owner_retained', 'runtime_recovery_owner_absent'
            )) OR
        (last_proof_outcome = 'failed_terminal' AND
            kind IN ('stop_native_tunnel', 'cleanup_superseded_tunnel') AND
            last_proof_native_owner_observation IS 'cleanup_owner_retained') OR
        (last_proof_outcome = 'failed_terminal' AND
            kind NOT IN (
                'start_native_tunnel', 'reload_native_tunnel', 'rollback_native_tunnel',
                'stop_native_tunnel', 'cleanup_superseded_tunnel'
            ) AND last_proof_native_owner_observation IS NULL)
    ),
    CHECK (
        (last_proof_cleanup_token IS NULL AND last_proof_cleanup_generation IS NULL AND
            last_proof_cleanup_revision IS NULL AND last_proof_cleanup_updated_unix_ms IS NULL) OR
        (last_proof_cleanup_token IS NOT NULL AND length(last_proof_cleanup_token) = 64 AND
            last_proof_cleanup_token NOT GLOB '*[^0-9a-f]*' AND
            last_proof_cleanup_generation IS NOT NULL AND last_proof_cleanup_generation > 0 AND
            last_proof_cleanup_revision IS NOT NULL AND last_proof_cleanup_revision > 0 AND
            last_proof_cleanup_updated_unix_ms IS NOT NULL AND
            last_proof_cleanup_updated_unix_ms > 0)
    ),
    CHECK (
        last_proof_desired_artifact_sha256 IS NULL OR
            (last_proof_outcome = 'succeeded' AND kind IN (
                'prepare_start_artifact', 'prepare_tunnel_preferences_artifact',
                'request_vpn_permission', 'start_native_tunnel', 'reload_native_tunnel',
                'rollback_native_tunnel'
            ))
    ),
    CHECK (
        last_proof_cleanup_token IS NULL OR
            (last_proof_outcome = 'succeeded' AND
                kind IN ('stop_native_tunnel', 'cleanup_superseded_tunnel'))
    ),
    CHECK (
        last_proof_id IS NULL OR
        (last_proof_outcome = 'succeeded' AND last_proof_detail IS NULL) OR
        (last_proof_outcome IN ('failed_terminal', 'cancelled') AND last_proof_detail IS NOT NULL) OR
        (last_proof_outcome = 'unknown' AND last_proof_detail IS NOT NULL) OR
        (last_proof_outcome = 'not_applied' AND last_proof_detail IS NULL) OR
        (last_proof_outcome = 'runtime_lost' AND last_proof_detail IS NOT NULL)
    ),
    CHECK (
        last_proof_native_runtime_fence_fingerprint IS NULL OR
        (last_proof_id IS NOT NULL AND kind IN (
            'start_native_tunnel', 'reload_native_tunnel', 'rollback_native_tunnel',
            'stop_native_tunnel', 'cleanup_superseded_tunnel'
        ) AND last_proof_outcome IN (
            'succeeded', 'failed_terminal', 'not_applied', 'runtime_lost'
        ))
    ),
    CHECK (
        state NOT IN ('unknown', 'succeeded', 'failed_terminal', 'cancelled') OR
            last_proof_id IS NOT NULL
    ),
    CHECK (
        (state = 'ready' AND attempt = 0 AND last_proof_id IS NULL) OR
        (state = 'ready' AND attempt > 0 AND
            last_proof_outcome IN ('not_applied', 'runtime_lost')) OR
        (state = 'claimed' AND last_proof_id IS NULL) OR
        (state = 'claimed' AND last_proof_outcome IN ('not_applied', 'runtime_lost')) OR
        (state = 'unknown' AND last_proof_outcome = 'unknown') OR
        (state = 'succeeded' AND last_proof_outcome = 'succeeded') OR
        (state = 'failed_terminal' AND last_proof_outcome = 'failed_terminal') OR
        (state = 'cancelled' AND last_proof_outcome = 'cancelled')
    )
) WITHOUT ROWID;

CREATE INDEX host_command_effects_ready_index
    ON host_command_effects(state ASC, lease_until_unix_ms ASC, created_unix_ms ASC, effect_id ASC);

CREATE UNIQUE INDEX host_command_effects_one_open_per_command
    ON host_command_effects(command_logical_id)
    WHERE state IN ('ready', 'claimed', 'unknown');

CREATE INDEX host_command_effects_desired_content_index
    ON host_command_effects(desired_artifact_content_sha256 ASC, desired_artifact_size_bytes ASC)
    WHERE desired_artifact_content_sha256 IS NOT NULL;

CREATE INDEX host_command_effects_applied_content_index
    ON host_command_effects(applied_artifact_content_sha256 ASC, applied_artifact_size_bytes ASC)
    WHERE applied_artifact_content_sha256 IS NOT NULL;

CREATE TRIGGER host_command_effects_capacity
BEFORE INSERT ON host_command_effects
WHEN COALESCE(
    (SELECT effect_count FROM host_history_cardinality WHERE singleton = 1),
    2048
) >= 2048
BEGIN
    SELECT RAISE(ABORT, 'host command effect capacity exceeded');
END;

CREATE TRIGGER host_command_effects_identity_insert_guard
BEFORE INSERT ON host_command_effects
WHEN EXISTS (
    SELECT 1 FROM host_command_effects
    WHERE effect_id = NEW.effect_id OR (
        command_logical_id = NEW.command_logical_id AND
        command_ordinal = NEW.command_ordinal
    ) OR (
        NEW.state IN ('ready', 'claimed', 'unknown') AND
        command_logical_id = NEW.command_logical_id AND
        state IN ('ready', 'claimed', 'unknown')
    )
)
BEGIN
    SELECT RAISE(ABORT, 'host command effect identity or open slot already exists');
END;

CREATE TRIGGER host_command_effects_identity_update_guard
BEFORE UPDATE OF effect_id, command_logical_id, command_ordinal, state ON host_command_effects
WHEN NEW.effect_id <> OLD.effect_id OR
    NEW.command_logical_id <> OLD.command_logical_id OR
    NEW.command_ordinal <> OLD.command_ordinal OR EXISTS (
        SELECT 1 FROM host_command_effects
        WHERE NEW.state IN ('ready', 'claimed', 'unknown') AND
            effect_id <> OLD.effect_id AND
            command_logical_id = NEW.command_logical_id AND
            state IN ('ready', 'claimed', 'unknown')
    )
BEGIN
    SELECT RAISE(ABORT, 'host command effect identity is immutable or open slot is occupied');
END;

CREATE TRIGGER host_command_effects_cardinality_insert
AFTER INSERT ON host_command_effects
BEGIN
    UPDATE host_history_cardinality
       SET effect_count = effect_count + 1,
           mutation_revision = CASE
               WHEN mutation_revision = 9223372036854775807 THEN 0
               ELSE mutation_revision + 1
           END
     WHERE singleton = 1 AND effect_count < 2048;
    SELECT RAISE(ABORT, 'host command effect cardinality advance failed')
    WHERE changes() <> 1;
END;

CREATE TRIGGER host_command_effects_cardinality_delete
AFTER DELETE ON host_command_effects
BEGIN
    UPDATE host_history_cardinality
       SET effect_count = effect_count - 1,
           mutation_revision = CASE
               WHEN mutation_revision = 9223372036854775807 THEN 0
               ELSE mutation_revision + 1
           END
     WHERE singleton = 1 AND effect_count > 0;
    SELECT RAISE(ABORT, 'host command effect cardinality release failed')
    WHERE changes() <> 1;
END;

CREATE TRIGGER host_command_effects_mutation_update
AFTER UPDATE ON host_command_effects
BEGIN
    UPDATE host_history_cardinality
       SET mutation_revision = CASE
               WHEN mutation_revision = 9223372036854775807 THEN 0
               ELSE mutation_revision + 1
           END
     WHERE singleton = 1;
    SELECT RAISE(ABORT, 'host command effect mutation witness advance failed')
    WHERE changes() <> 1;
END;

CREATE TRIGGER host_commands_history_floor_insert_guard
BEFORE INSERT ON host_commands
WHEN EXISTS (
    SELECT 1 FROM platform_meta
    WHERE singleton = 1 AND NEW.created_unix_ms <= dedupe_floor_unix_ms
)
BEGIN
    SELECT RAISE(ABORT, 'host command is at or below the durable history floor');
END;

CREATE TRIGGER host_commands_history_floor_update_guard
BEFORE UPDATE OF created_unix_ms ON host_commands
WHEN EXISTS (
    SELECT 1 FROM platform_meta
    WHERE singleton = 1 AND NEW.created_unix_ms <= dedupe_floor_unix_ms
)
BEGIN
    SELECT RAISE(ABORT, 'host command is at or below the durable history floor');
END;

CREATE TRIGGER host_command_effects_history_floor_insert_guard
BEFORE INSERT ON host_command_effects
WHEN EXISTS (
    SELECT 1 FROM platform_meta
    WHERE singleton = 1 AND NEW.created_unix_ms <= effect_history_floor_unix_ms
)
BEGIN
    SELECT RAISE(ABORT, 'host command effect is at or below the durable history floor');
END;

CREATE TRIGGER host_command_effects_history_floor_update_guard
BEFORE UPDATE OF created_unix_ms ON host_command_effects
WHEN EXISTS (
    SELECT 1 FROM platform_meta
    WHERE singleton = 1 AND NEW.created_unix_ms <= effect_history_floor_unix_ms
)
BEGIN
    SELECT RAISE(ABORT, 'host command effect is at or below the durable history floor');
END;

CREATE TRIGGER platform_meta_history_floor_insert_guard
BEFORE INSERT ON platform_meta
WHEN EXISTS (
    SELECT 1 FROM host_commands
    WHERE created_unix_ms <= NEW.dedupe_floor_unix_ms
) OR EXISTS (
    SELECT 1 FROM host_command_effects
    WHERE created_unix_ms <= NEW.effect_history_floor_unix_ms
)
BEGIN
    SELECT RAISE(ABORT, 'durable history floor retains evicted Host history');
END;

CREATE TRIGGER platform_meta_history_floor_update_guard
BEFORE UPDATE OF dedupe_floor_unix_ms, effect_history_floor_unix_ms ON platform_meta
WHEN NEW.dedupe_floor_unix_ms < OLD.dedupe_floor_unix_ms OR
    NEW.effect_history_floor_unix_ms < OLD.effect_history_floor_unix_ms OR
    ((NEW.dedupe_floor_unix_ms > OLD.dedupe_floor_unix_ms OR
        NEW.effect_history_floor_unix_ms > OLD.effect_history_floor_unix_ms) AND
        (OLD.host_generation = 9223372036854775807 OR
            NEW.host_lineage <> OLD.host_lineage OR
            NEW.host_generation <> OLD.host_generation + 1)) OR
    EXISTS (
        SELECT 1 FROM host_commands
        WHERE created_unix_ms <= NEW.dedupe_floor_unix_ms
    ) OR EXISTS (
        SELECT 1 FROM host_command_effects
        WHERE created_unix_ms <= NEW.effect_history_floor_unix_ms
    )
BEGIN
    SELECT RAISE(ABORT, 'durable history floor is invalid');
END;

-- Every retained command owns a manifest, including a command with a legitimate empty history.
-- The full command identity prevents a same-logical-ID manifest from masking changed provenance.
CREATE TABLE host_command_effect_manifests (
    command_logical_id TEXT NOT NULL PRIMARY KEY,
    command_operation TEXT NOT NULL CHECK (
        command_operation IN (
            'OPERATION_UPDATE_UI_PREFERENCES',
            'OPERATION_APPLY_TUNNEL_PREFERENCES',
            'OPERATION_START_TUNNEL',
            'OPERATION_STOP_TUNNEL',
            'OPERATION_RECOVER_TUNNEL_SESSION',
            'INTERNAL_RECONCILE_CORE_RUNTIME_MUTATION',
            'INTERNAL_RECONCILE_CORE_RUNTIME_SNAPSHOT',
            'INTERNAL_RESTORE_NATIVE_RUNTIME'
        )
    ),
    command_payload_fingerprint TEXT NOT NULL,
    command_created_unix_ms INTEGER NOT NULL CHECK (command_created_unix_ms > 0),
    command_expires_unix_ms INTEGER NOT NULL
        CHECK (command_expires_unix_ms > command_created_unix_ms),
    effect_count INTEGER NOT NULL CHECK (effect_count >= 0),
    last_ordinal INTEGER NOT NULL CHECK (last_ordinal >= 0),
    FOREIGN KEY (
        command_logical_id,
        command_operation,
        command_payload_fingerprint,
        command_created_unix_ms,
        command_expires_unix_ms
    ) REFERENCES host_commands(
        logical_id,
        operation,
        payload_fingerprint,
        created_unix_ms,
        expires_unix_ms
    ) ON UPDATE RESTRICT ON DELETE CASCADE,
    CHECK (
        (effect_count = 0 AND last_ordinal = 0) OR
        (effect_count > 0 AND last_ordinal = effect_count)
    )
) WITHOUT ROWID;

CREATE TRIGGER host_command_effect_manifests_mutation_insert
AFTER INSERT ON host_command_effect_manifests
BEGIN
    UPDATE host_history_cardinality
       SET mutation_revision = CASE
               WHEN mutation_revision = 9223372036854775807 THEN 0
               ELSE mutation_revision + 1
           END
     WHERE singleton = 1;
    SELECT RAISE(ABORT, 'host command effect manifest mutation witness advance failed')
    WHERE changes() <> 1;
END;

CREATE TRIGGER host_command_effect_manifests_mutation_update
AFTER UPDATE ON host_command_effect_manifests
BEGIN
    UPDATE host_history_cardinality
       SET mutation_revision = CASE
               WHEN mutation_revision = 9223372036854775807 THEN 0
               ELSE mutation_revision + 1
           END
     WHERE singleton = 1;
    SELECT RAISE(ABORT, 'host command effect manifest mutation witness advance failed')
    WHERE changes() <> 1;
END;

CREATE TRIGGER host_command_effect_manifests_mutation_delete
AFTER DELETE ON host_command_effect_manifests
BEGIN
    UPDATE host_history_cardinality
       SET mutation_revision = CASE
               WHEN mutation_revision = 9223372036854775807 THEN 0
               ELSE mutation_revision + 1
           END
     WHERE singleton = 1;
    SELECT RAISE(ABORT, 'host command effect manifest mutation witness advance failed')
    WHERE changes() <> 1;
END;

CREATE TABLE artifact_lifecycle_state (
    singleton INTEGER NOT NULL PRIMARY KEY CHECK (singleton = 1),
    snapshot BLOB NOT NULL CHECK (
        typeof(snapshot) = 'blob' AND length(snapshot) BETWEEN 1 AND 262144
    ),
    epoch INTEGER NOT NULL CHECK (epoch > 0),
    UNIQUE (singleton, epoch),
    FOREIGN KEY (singleton) REFERENCES platform_meta(singleton) ON DELETE CASCADE
);

-- Complete descriptor projection retained separately from the compact checksummed snapshot.
-- Each row is a durable GC pin; descriptor provenance is part of identity even when bytes dedupe.
CREATE TABLE artifact_lifecycle_references (
    lifecycle_singleton INTEGER NOT NULL CHECK (lifecycle_singleton = 1),
    lifecycle_epoch INTEGER NOT NULL CHECK (lifecycle_epoch > 0),
    content_sha256 TEXT NOT NULL
        CHECK (length(content_sha256) = 64 AND content_sha256 NOT GLOB '*[^0-9a-f]*'),
    content_size_bytes INTEGER NOT NULL CHECK (content_size_bytes BETWEEN 1 AND 4194304),
    source_lineage TEXT NOT NULL
        CHECK (
            length(source_lineage) = 35 AND substr(source_lineage, 1, 3) = 's1:' AND
            substr(source_lineage, 4) NOT GLOB '*[^0-9a-f]*'
        ),
    source_generation INTEGER NOT NULL CHECK (source_generation > 0),
    smart_routing INTEGER NOT NULL CHECK (smart_routing IN (0, 1)),
    PRIMARY KEY (
        content_sha256,
        content_size_bytes,
        source_lineage,
        source_generation,
        smart_routing
    ),
    FOREIGN KEY (lifecycle_singleton, lifecycle_epoch)
        REFERENCES artifact_lifecycle_state(singleton, epoch)
        ON UPDATE CASCADE ON DELETE CASCADE,
    FOREIGN KEY (content_sha256, content_size_bytes)
        REFERENCES tunnel_artifacts(sha256, size_bytes)
        ON UPDATE RESTRICT ON DELETE RESTRICT
) WITHOUT ROWID;

CREATE INDEX artifact_lifecycle_references_content_index
    ON artifact_lifecycle_references(content_sha256 ASC, content_size_bytes ASC);

CREATE TRIGGER artifact_lifecycle_references_capacity
BEFORE INSERT ON artifact_lifecycle_references
WHEN (SELECT count(*) FROM artifact_lifecycle_references) >= 512
BEGIN
    SELECT RAISE(ABORT, 'artifact lifecycle reference capacity exceeded');
END;

-- Compact ownership pointers. Command/effect detail remains in their canonical history tables.
-- A reserved Stop is inseparable from its execution owner, exact blocker, cleanup cursor, and wait
-- reason; no partial reservation can survive a transaction.
CREATE TABLE host_lifecycle_ownership (
    singleton INTEGER NOT NULL PRIMARY KEY CHECK (singleton = 1),
    execution_owner_logical_id TEXT,
    reserved_stop_logical_id TEXT,
    blocking_owner_logical_id TEXT,
    blocking_effect_id TEXT,
    cleanup_token TEXT,
    cleanup_generation INTEGER,
    cleanup_revision INTEGER,
    cleanup_updated_unix_ms INTEGER,
    wait_reason TEXT CHECK (
        wait_reason IS NULL OR wait_reason IN ('active_native_claim', 'unknown_native_outcome')
    ),
    FOREIGN KEY (singleton) REFERENCES platform_meta(singleton) ON DELETE CASCADE,
    FOREIGN KEY (execution_owner_logical_id)
        REFERENCES host_commands(logical_id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    FOREIGN KEY (reserved_stop_logical_id)
        REFERENCES host_commands(logical_id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    FOREIGN KEY (blocking_owner_logical_id)
        REFERENCES host_commands(logical_id) ON UPDATE RESTRICT ON DELETE RESTRICT,
    FOREIGN KEY (blocking_effect_id, blocking_owner_logical_id)
        REFERENCES host_command_effects(effect_id, command_logical_id)
        ON UPDATE RESTRICT ON DELETE RESTRICT,
    CHECK (
        (reserved_stop_logical_id IS NULL AND blocking_owner_logical_id IS NULL AND
            blocking_effect_id IS NULL AND cleanup_token IS NULL AND cleanup_generation IS NULL AND
            cleanup_revision IS NULL AND cleanup_updated_unix_ms IS NULL AND wait_reason IS NULL) OR
        (execution_owner_logical_id IS NOT NULL AND reserved_stop_logical_id IS NOT NULL AND
            reserved_stop_logical_id <> execution_owner_logical_id AND
            blocking_owner_logical_id = execution_owner_logical_id AND
            blocking_effect_id IS NOT NULL AND cleanup_token IS NOT NULL AND
            length(cleanup_token) = 64 AND cleanup_token NOT GLOB '*[^0-9a-f]*' AND
            cleanup_generation IS NOT NULL AND cleanup_generation > 0 AND
            cleanup_revision IS NOT NULL AND cleanup_revision > 0 AND
            cleanup_updated_unix_ms IS NOT NULL AND cleanup_updated_unix_ms > 0 AND
            wait_reason IS NOT NULL)
    )
);

CREATE TRIGGER host_lifecycle_ownership_mutation_insert
AFTER INSERT ON host_lifecycle_ownership
BEGIN
    UPDATE host_history_cardinality
       SET mutation_revision = CASE
               WHEN mutation_revision = 9223372036854775807 THEN 0
               ELSE mutation_revision + 1
           END
     WHERE singleton = 1;
    SELECT RAISE(ABORT, 'host lifecycle ownership mutation witness advance failed')
    WHERE changes() <> 1;
END;

CREATE TRIGGER host_lifecycle_ownership_mutation_update
AFTER UPDATE ON host_lifecycle_ownership
BEGIN
    UPDATE host_history_cardinality
       SET mutation_revision = CASE
               WHEN mutation_revision = 9223372036854775807 THEN 0
               ELSE mutation_revision + 1
           END
     WHERE singleton = 1;
    SELECT RAISE(ABORT, 'host lifecycle ownership mutation witness advance failed')
    WHERE changes() <> 1;
END;

CREATE TRIGGER host_lifecycle_ownership_mutation_delete
AFTER DELETE ON host_lifecycle_ownership
BEGIN
    UPDATE host_history_cardinality
       SET mutation_revision = CASE
               WHEN mutation_revision = 9223372036854775807 THEN 0
               ELSE mutation_revision + 1
           END
     WHERE singleton = 1;
    SELECT RAISE(ABORT, 'host lifecycle ownership mutation witness advance failed')
    WHERE changes() <> 1;
END;

CREATE TABLE corrupt_tunnel_snapshot (
    singleton INTEGER NOT NULL PRIMARY KEY CHECK (singleton = 1),
    sha256 TEXT NOT NULL
        CHECK (length(sha256) = 64 AND sha256 NOT GLOB '*[^0-9a-f]*'),
    size_bytes INTEGER NOT NULL CHECK (size_bytes >= 0),
    FOREIGN KEY (singleton) REFERENCES platform_meta(singleton) ON DELETE CASCADE
);
