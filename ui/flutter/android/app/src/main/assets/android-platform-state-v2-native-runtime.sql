-- Claim-bound native execution history. A receipt is durable execution evidence only; the Host
-- observer must additionally bind it to one stable native_runtime_state revision.
CREATE TABLE native_runtime_receipts (
    authority_singleton INTEGER NOT NULL DEFAULT 1 CHECK (authority_singleton = 1),
    effect_id TEXT NOT NULL
        CHECK (
            length(effect_id) = 35 AND substr(effect_id, 1, 3) = 'e1:' AND
            substr(effect_id, 4) NOT GLOB '*[^0-9a-f]*'
        ),
    attempt INTEGER NOT NULL CHECK (attempt > 0),
    claim_fingerprint TEXT NOT NULL
        CHECK (
            length(claim_fingerprint) = 71 AND
            substr(claim_fingerprint, 1, 7) = 'sha256:' AND
            substr(claim_fingerprint, 8) NOT GLOB '*[^0-9a-f]*'
        ),
    kind TEXT NOT NULL CHECK (
        kind IN (
            'start_native_tunnel',
            'reload_native_tunnel',
            'rollback_native_tunnel',
            'stop_native_tunnel',
            'cleanup_superseded_tunnel'
        )
    ),
    process_epoch TEXT NOT NULL
        CHECK (
            length(process_epoch) = 68 AND substr(process_epoch, 1, 4) = 'pe1:' AND
            substr(process_epoch, 5) NOT GLOB '*[^0-9a-f]*'
        ),
    service_generation INTEGER NOT NULL CHECK (service_generation >= 0),
    origin TEXT NOT NULL CHECK (origin IN ('service_dispatch', 'sealed_before_dispatch')),
    phase TEXT NOT NULL CHECK (
        phase IN (
            'registered', 'dispatching', 'succeeded', 'failed',
            'not_observed', 'unknown', 'runtime_lost'
        )
    ),
    resource_revision INTEGER NOT NULL CHECK (resource_revision > 0),
    registered_unix_ms INTEGER NOT NULL CHECK (registered_unix_ms > 0),
    recorded_unix_ms INTEGER NOT NULL CHECK (recorded_unix_ms >= registered_unix_ms),
    external_witness_id TEXT NOT NULL CHECK (
        length(external_witness_id) BETWEEN 1 AND 256 AND
        external_witness_id NOT GLOB '*[^A-Za-z0-9._:/-]*'
    ),
    recovery_authorization_fingerprint TEXT CHECK (
        recovery_authorization_fingerprint IS NULL OR (
            length(recovery_authorization_fingerprint) = 71 AND
            substr(recovery_authorization_fingerprint, 1, 7) = 'sha256:' AND
            substr(recovery_authorization_fingerprint, 8) NOT GLOB '*[^0-9a-f]*'
        )
    ),
    outcome_token TEXT,
    outcome_generation INTEGER,
    outcome_revision INTEGER,
    outcome_updated_unix_ms INTEGER,
    outcome_artifact_sha256 TEXT,
    outcome_artifact_size_bytes INTEGER,
    outcome_source_lineage TEXT,
    outcome_source_generation INTEGER,
    outcome_smart_routing INTEGER,
    detail TEXT CHECK (
        detail IS NULL OR (
            length(detail) BETWEEN 1 AND 512 AND detail = trim(detail)
        )
    ),
    PRIMARY KEY (
        effect_id,
        attempt,
        claim_fingerprint,
        kind,
        process_epoch,
        service_generation
    ),
    FOREIGN KEY (authority_singleton)
        REFERENCES platform_meta(singleton) ON UPDATE RESTRICT ON DELETE CASCADE,
    CHECK (
        (outcome_token IS NULL AND outcome_generation IS NULL AND outcome_revision IS NULL AND
            outcome_updated_unix_ms IS NULL AND outcome_artifact_sha256 IS NULL AND
            outcome_artifact_size_bytes IS NULL AND outcome_source_lineage IS NULL AND
            outcome_source_generation IS NULL AND outcome_smart_routing IS NULL) OR
        (outcome_token IS NOT NULL AND length(outcome_token) = 64 AND
            outcome_token NOT GLOB '*[^0-9a-f]*' AND outcome_generation IS NOT NULL AND
            outcome_generation > 0 AND outcome_revision IS NOT NULL AND outcome_revision > 0 AND
            outcome_updated_unix_ms IS NOT NULL AND outcome_updated_unix_ms > 0 AND
            outcome_updated_unix_ms <= recorded_unix_ms AND outcome_artifact_sha256 IS NOT NULL AND
            length(outcome_artifact_sha256) = 64 AND
            outcome_artifact_sha256 NOT GLOB '*[^0-9a-f]*' AND
            outcome_artifact_size_bytes IS NOT NULL AND
            outcome_artifact_size_bytes BETWEEN 1 AND 4194304 AND
            outcome_source_lineage IS NOT NULL AND length(outcome_source_lineage) = 35 AND
            substr(outcome_source_lineage, 1, 3) = 's1:' AND
            substr(outcome_source_lineage, 4) NOT GLOB '*[^0-9a-f]*' AND
            outcome_source_generation IS NOT NULL AND outcome_source_generation > 0 AND
            outcome_smart_routing IS NOT NULL AND outcome_smart_routing IN (0, 1))
    ),
    CHECK (
        (phase IN ('registered', 'dispatching') AND
            outcome_token IS NULL AND detail IS NULL) OR
        (phase IN ('succeeded', 'not_observed') AND detail IS NULL) OR
        (phase IN ('failed', 'unknown') AND detail IS NOT NULL) OR
        (phase = 'runtime_lost' AND outcome_token IS NULL AND detail IS NOT NULL)
    ),
    CHECK (
        (phase = 'registered' AND resource_revision % 2 = 0) OR
        (phase = 'dispatching' AND resource_revision % 2 = 1) OR
        (phase NOT IN ('registered', 'dispatching') AND resource_revision % 2 = 0)
    ),
    CHECK (
        recovery_authorization_fingerprint IS NULL OR
            kind IN ('reload_native_tunnel', 'rollback_native_tunnel')
    ),
    CHECK (
        (origin = 'service_dispatch' AND service_generation > 0) OR
        (origin = 'sealed_before_dispatch' AND service_generation = 0 AND
            phase = 'not_observed' AND outcome_token IS NULL AND detail IS NULL AND
            recovery_authorization_fingerprint IS NULL)
    )
) WITHOUT ROWID;

CREATE UNIQUE INDEX native_runtime_receipts_one_per_claim
    ON native_runtime_receipts(effect_id, attempt, claim_fingerprint, kind, process_epoch);

CREATE UNIQUE INDEX native_runtime_receipts_one_open_per_service
    ON native_runtime_receipts(process_epoch, service_generation)
    WHERE phase IN ('registered', 'dispatching');

CREATE INDEX native_runtime_receipts_gc_index
    ON native_runtime_receipts(phase ASC, recorded_unix_ms ASC, effect_id ASC, attempt ASC);

CREATE TRIGGER native_runtime_receipts_capacity
BEFORE INSERT ON native_runtime_receipts
WHEN (SELECT count(*) FROM native_runtime_receipts) >= 4096
BEGIN
    SELECT RAISE(ABORT, 'native runtime receipt capacity exceeded');
END;

CREATE TRIGGER native_runtime_receipts_claim_guard
BEFORE INSERT ON native_runtime_receipts
WHEN NOT (
    (NEW.origin = 'service_dispatch' AND EXISTS (
        SELECT 1 FROM host_command_effects AS effect
        WHERE effect.effect_id = NEW.effect_id
          AND effect.kind = NEW.kind
          AND effect.attempt = NEW.attempt
          AND effect.state = 'claimed'
          AND effect.lease_owner = 'android-durable-host:' || NEW.process_epoch
    )) OR
    (NEW.origin = 'sealed_before_dispatch' AND EXISTS (
        SELECT 1 FROM host_command_effects AS effect
        WHERE effect.effect_id = NEW.effect_id
          AND effect.kind = NEW.kind
          AND effect.attempt = NEW.attempt
          AND effect.lease_owner = 'android-durable-host:' || NEW.process_epoch
          AND (
              effect.state = 'unknown' OR
              (
                  effect.state = 'claimed' AND (
                      effect.lease_until_unix_ms <= NEW.recorded_unix_ms OR
                      (
                          effect.lease_until_unix_ms > NEW.recorded_unix_ms AND
                          NEW.kind = 'stop_native_tunnel' AND
                          EXISTS (
                              SELECT 1 FROM native_runtime_state AS runtime
                              WHERE runtime.singleton = 1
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
          )
    ))
)
BEGIN
    SELECT RAISE(ABORT, 'native runtime receipt does not bind a claimed Host effect');
END;

CREATE TRIGGER native_runtime_receipts_transition_guard
BEFORE UPDATE ON native_runtime_receipts
WHEN
    OLD.authority_singleton <> NEW.authority_singleton OR
    OLD.effect_id <> NEW.effect_id OR OLD.attempt <> NEW.attempt OR
    OLD.claim_fingerprint <> NEW.claim_fingerprint OR OLD.kind <> NEW.kind OR
    OLD.process_epoch <> NEW.process_epoch OR
    OLD.service_generation <> NEW.service_generation OR
    OLD.origin <> NEW.origin OR
    OLD.registered_unix_ms <> NEW.registered_unix_ms OR
    OLD.recovery_authorization_fingerprint IS NOT NEW.recovery_authorization_fingerprint OR
    OLD.phase NOT IN ('registered', 'dispatching') OR
    NOT (
        (OLD.phase = 'registered' AND NEW.phase IN (
            'dispatching', 'succeeded', 'failed', 'not_observed', 'unknown', 'runtime_lost'
        )) OR
        (OLD.phase = 'dispatching' AND NEW.phase IN (
            'succeeded', 'failed', 'not_observed', 'unknown', 'runtime_lost'
        ))
    ) OR
    NEW.resource_revision <= OLD.resource_revision OR
    NEW.recorded_unix_ms < OLD.recorded_unix_ms
BEGIN
    SELECT RAISE(ABORT, 'native runtime receipt transition is invalid or terminal');
END;

CREATE TRIGGER native_runtime_receipts_delete_guard
BEFORE DELETE ON native_runtime_receipts
WHEN
    OLD.phase IN ('registered', 'dispatching') OR
    EXISTS (
        SELECT 1 FROM host_command_effects AS effect
        WHERE effect.effect_id = OLD.effect_id
          AND effect.state IN ('ready', 'claimed', 'unknown')
          AND (
              effect.attempt = OLD.attempt OR
              effect.last_proof_claim_fingerprint = OLD.claim_fingerprint
          )
    )
BEGIN
    SELECT RAISE(ABORT, 'native runtime receipt is still required by Host authority');
END;

-- Current-process write-ahead fence. This is not an applied-owner authority projection.
CREATE TABLE native_runtime_state (
    singleton INTEGER NOT NULL PRIMARY KEY CHECK (singleton = 1),
    process_epoch TEXT NOT NULL
        CHECK (
            length(process_epoch) = 68 AND substr(process_epoch, 1, 4) = 'pe1:' AND
            substr(process_epoch, 5) NOT GLOB '*[^0-9a-f]*'
        ),
    process_started_unix_ms INTEGER NOT NULL CHECK (process_started_unix_ms > 0),
    service_generation INTEGER CHECK (service_generation IS NULL OR service_generation > 0),
    lifecycle TEXT NOT NULL CHECK (
        lifecycle IN ('detached', 'attached', 'foreground_ready', 'retired')
    ),
    resource_revision INTEGER NOT NULL CHECK (resource_revision >= 0),
    active_effect_id TEXT,
    active_attempt INTEGER,
    active_claim_fingerprint TEXT,
    active_kind TEXT,
    active_process_epoch TEXT,
    active_service_generation INTEGER,
    observed_token TEXT,
    observed_generation INTEGER,
    observed_revision INTEGER,
    observed_updated_unix_ms INTEGER,
    observed_artifact_sha256 TEXT,
    observed_artifact_size_bytes INTEGER,
    observed_source_lineage TEXT,
    observed_source_generation INTEGER,
    observed_smart_routing INTEGER,
    updated_unix_ms INTEGER NOT NULL CHECK (updated_unix_ms >= process_started_unix_ms),
    external_witness_id TEXT NOT NULL CHECK (
        length(external_witness_id) BETWEEN 1 AND 256 AND
        external_witness_id NOT GLOB '*[^A-Za-z0-9._:/-]*'
    ),
    detail TEXT CHECK (
        detail IS NULL OR (
            length(detail) BETWEEN 1 AND 512 AND detail = trim(detail)
        )
    ),
    FOREIGN KEY (singleton)
        REFERENCES platform_meta(singleton) ON UPDATE RESTRICT ON DELETE CASCADE,
    CHECK (
        (active_effect_id IS NULL AND active_attempt IS NULL AND
            active_claim_fingerprint IS NULL AND active_kind IS NULL AND
            active_process_epoch IS NULL AND active_service_generation IS NULL) OR
        (active_effect_id IS NOT NULL AND length(active_effect_id) = 35 AND
            substr(active_effect_id, 1, 3) = 'e1:' AND
            substr(active_effect_id, 4) NOT GLOB '*[^0-9a-f]*' AND
            active_attempt IS NOT NULL AND active_attempt > 0 AND
            active_claim_fingerprint IS NOT NULL AND length(active_claim_fingerprint) = 71 AND
            substr(active_claim_fingerprint, 1, 7) = 'sha256:' AND
            substr(active_claim_fingerprint, 8) NOT GLOB '*[^0-9a-f]*' AND
            active_kind IN (
                'start_native_tunnel', 'reload_native_tunnel', 'rollback_native_tunnel',
                'stop_native_tunnel', 'cleanup_superseded_tunnel'
            ) AND active_process_epoch = process_epoch AND
            active_service_generation = service_generation)
    ),
    CHECK (
        (observed_token IS NULL AND observed_generation IS NULL AND observed_revision IS NULL AND
            observed_updated_unix_ms IS NULL AND observed_artifact_sha256 IS NULL AND
            observed_artifact_size_bytes IS NULL AND observed_source_lineage IS NULL AND
            observed_source_generation IS NULL AND observed_smart_routing IS NULL) OR
        (observed_token IS NOT NULL AND length(observed_token) = 64 AND
            observed_token NOT GLOB '*[^0-9a-f]*' AND observed_generation IS NOT NULL AND
            observed_generation > 0 AND observed_revision IS NOT NULL AND observed_revision > 0 AND
            observed_updated_unix_ms IS NOT NULL AND observed_updated_unix_ms > 0 AND
            observed_updated_unix_ms <= updated_unix_ms AND observed_artifact_sha256 IS NOT NULL AND
            length(observed_artifact_sha256) = 64 AND
            observed_artifact_sha256 NOT GLOB '*[^0-9a-f]*' AND
            observed_artifact_size_bytes IS NOT NULL AND
            observed_artifact_size_bytes BETWEEN 1 AND 4194304 AND
            observed_source_lineage IS NOT NULL AND length(observed_source_lineage) = 35 AND
            substr(observed_source_lineage, 1, 3) = 's1:' AND
            substr(observed_source_lineage, 4) NOT GLOB '*[^0-9a-f]*' AND
            observed_source_generation IS NOT NULL AND observed_source_generation > 0 AND
            observed_smart_routing IS NOT NULL AND observed_smart_routing IN (0, 1))
    ),
    CHECK (
        (lifecycle = 'detached' AND service_generation IS NULL AND
            active_effect_id IS NULL AND observed_token IS NULL AND detail IS NULL AND
            resource_revision % 2 = 0) OR
        (lifecycle = 'attached' AND service_generation IS NOT NULL AND
            active_effect_id IS NULL AND observed_token IS NULL AND detail IS NULL AND
            resource_revision % 2 = 0) OR
        (lifecycle = 'foreground_ready' AND service_generation IS NOT NULL AND detail IS NULL AND
            ((active_effect_id IS NULL AND resource_revision % 2 = 0) OR
                (active_effect_id IS NOT NULL AND resource_revision % 2 = 1))) OR
        (lifecycle = 'retired' AND service_generation IS NOT NULL AND
            active_effect_id IS NULL AND observed_token IS NULL AND detail IS NOT NULL AND
            resource_revision % 2 = 0)
    )
);

CREATE TRIGGER native_runtime_state_transition_guard
BEFORE UPDATE ON native_runtime_state
WHEN
    OLD.singleton <> NEW.singleton OR NEW.resource_revision <= OLD.resource_revision OR
    (
        OLD.process_epoch = NEW.process_epoch AND
        OLD.process_started_unix_ms <> NEW.process_started_unix_ms
    ) OR
    (
        OLD.process_epoch <> NEW.process_epoch AND
        (NEW.lifecycle <> 'detached' OR NEW.service_generation IS NOT NULL)
    ) OR
    (
        OLD.process_epoch = NEW.process_epoch AND NOT (
            (OLD.lifecycle = NEW.lifecycle AND
                NEW.service_generation IS OLD.service_generation AND
                OLD.active_effect_id IS NULL AND NEW.active_effect_id IS NULL AND
                NEW.resource_revision % 2 = 0) OR
            (OLD.lifecycle = 'detached' AND NEW.lifecycle = 'attached' AND
                NEW.service_generation > COALESCE(OLD.service_generation, 0) AND
                NEW.resource_revision % 2 = 0) OR
            (OLD.lifecycle IN ('attached', 'foreground_ready') AND
                NEW.lifecycle IN ('attached', 'foreground_ready') AND
                NEW.service_generation = OLD.service_generation) OR
            (OLD.lifecycle IN ('attached', 'foreground_ready') AND
                NEW.lifecycle = 'retired' AND NEW.service_generation = OLD.service_generation)
            OR
            (OLD.lifecycle = 'retired' AND OLD.service_generation IS NOT NULL AND
                OLD.active_effect_id IS NULL AND OLD.observed_token IS NULL AND
                NEW.lifecycle = 'detached' AND NEW.service_generation IS NULL AND
                NEW.active_effect_id IS NULL AND NEW.observed_token IS NULL AND
                NEW.detail IS NULL AND NEW.resource_revision = OLD.resource_revision + 2 AND
                NEW.resource_revision % 2 = 0)
        )
    )
BEGIN
    SELECT RAISE(ABORT, 'native runtime state transition is invalid');
END;

CREATE TRIGGER native_runtime_state_delete_guard
BEFORE DELETE ON native_runtime_state
WHEN EXISTS (SELECT 1 FROM platform_meta WHERE singleton = OLD.singleton)
BEGIN
    SELECT RAISE(ABORT, 'native runtime state cannot be deleted while authority is installed');
END;
