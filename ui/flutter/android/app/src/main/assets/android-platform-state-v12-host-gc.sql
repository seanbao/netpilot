-- Hash-only transaction witness: fixed 7-day verification window, no original payload storage.
CREATE TABLE host_history_gc_witnesses (
    event_id INTEGER PRIMARY KEY,
    format_version INTEGER NOT NULL CHECK (format_version = 1),
    recorded_unix_ms INTEGER NOT NULL CHECK (recorded_unix_ms > 0),
    retain_until_unix_ms INTEGER NOT NULL CHECK (retain_until_unix_ms = recorded_unix_ms + 604800000),
    host_lineage_sha256 TEXT NOT NULL CHECK (length(host_lineage_sha256) = 64),
    predecessor_generation INTEGER NOT NULL CHECK (predecessor_generation > 0),
    candidate_generation INTEGER NOT NULL CHECK (candidate_generation = predecessor_generation + 1),
    payload_bytes INTEGER NOT NULL CHECK (payload_bytes BETWEEN 1 AND 1048576),
    payload_sha256 TEXT NOT NULL CHECK (length(payload_sha256) = 64),
    payload BLOB NOT NULL CHECK (typeof(payload) = 'blob' AND length(payload) = payload_bytes),
    UNIQUE (host_lineage_sha256, candidate_generation)
);
CREATE TRIGGER host_history_gc_witnesses_capacity BEFORE INSERT ON host_history_gc_witnesses
BEGIN
    SELECT RAISE(ABORT, 'Host GC witness capacity exceeded')
    WHERE (SELECT count(*) FROM host_history_gc_witnesses) >= 4096
        OR (SELECT coalesce(sum(payload_bytes), 0) FROM host_history_gc_witnesses) + NEW.payload_bytes > 8388608;
END;
CREATE TRIGGER host_history_gc_witnesses_immutable BEFORE UPDATE ON host_history_gc_witnesses
BEGIN
    SELECT RAISE(ABORT, 'Host GC witnesses are immutable');
END;
