"""Independent, hash-only verification of Android format-1 Host GC witnesses.

SQLite archive evidence is trusted only as a captured local artifact, not signed
attestation. This cannot turn a synthetic witness into real Android transaction
proof. It does reject internally inconsistent and before-row-mismatching events.
"""
from __future__ import annotations

import hashlib
import json
import math
import re
import sqlite3
import struct
from typing import Any

TABLE = "host_history_gc_witnesses"
WINDOW_MS = 604800000
MAX_EVENTS, MAX_BYTES, MAX_EVENT_BYTES = 4096, 8388608, 1048576
HASH = re.compile(r"[0-9a-f]{64}\Z")
COMMAND_TERMINAL = {"committed", "rejected_terminal", "outcome_evicted", "expired"}
EFFECT_TERMINAL = {"succeeded", "failed_terminal", "cancelled"}
HISTORY_TABLES = ("host_commands", "host_command_effects", "host_command_effect_manifests")
PIN_REASONS = {"Lifecycle", "Permission", "Artifact", "NativeReceipt", "PostCommit"}
BUNDLE_FIELDS = {"identity_sha256", "row_sha256", "manifest_row_sha256", "manifest_effect_count",
                 "state", "created_unix_ms", "updated_unix_ms", "expires_unix_ms", "terminal_unix_ms",
                 "pin_matches", "effects"}
EFFECT_FIELDS = {"identity_sha256", "command_identity_sha256", "ordinal", "row_sha256", "state",
                 "created_unix_ms", "updated_unix_ms", "terminal_unix_ms", "pin_matches"}
EVENT_FIELDS = {"format_version", "row_digest_version", "eligibility", "recorded_unix_ms",
    "retain_until_unix_ms", "host_lineage_sha256", "predecessor_generation", "candidate_generation",
    "before_command_floor", "after_command_floor", "before_effect_floor", "after_effect_floor",
    "removed_command_cutoff", "removed_effect_cutoff", "predecessor_command_count",
    "predecessor_effect_count", "candidate_command_count", "candidate_effect_count",
    "removed_command_count", "removed_effect_count", "retained_original_command_min",
    "retained_original_effect_min", "transaction_pin_count", "transaction_pins", "pin_policy",
    "ownership_row_sha256", "artifact_lifecycle_row_sha256", "bundles"}


class WitnessError(ValueError):
    """Fixed secret-safe messages only; never include SQLite values or JSON."""


def require(condition: bool) -> None:
    if not condition:
        raise WitnessError("Host GC witness or original bundle evidence is invalid")


def integer(value: Any, minimum: int = 0) -> bool:
    return type(value) is int and minimum <= value <= 9223372036854775807


def identity_digest(value: str) -> str:
    require(type(value) is str and bool(value))
    return hashlib.sha256(value.encode("utf-8")).hexdigest()


def row_digest(table: str, row: dict[str, Any]) -> str:
    """Sorted column name + Cursor SQLite type + int32-length typed bytes.

    Types match Android Cursor exactly: NULL=0, INTEGER=1, FLOAT=2,
    STRING=3, BLOB=4; integers and binary64 use network byte order.
    """
    md = hashlib.sha256()
    def field(body: bytes) -> None:
        require(len(body) <= 2147483647)
        md.update(struct.pack(">I", len(body)))
        md.update(body)
    field(b"netpilot-host-sqlite-row-v1")
    field(table.encode("utf-8"))
    for name in sorted(row):
        field(name.encode("utf-8"))
        value = row[name]
        if value is None:
            kind, body = 0, b""
        elif type(value) is int:
            require(-9223372036854775808 <= value <= 9223372036854775807)
            kind, body = 1, struct.pack(">q", value)
        elif type(value) is float:
            require(math.isfinite(value))
            kind, body = 2, struct.pack(">d", value)
        elif type(value) is str:
            kind, body = 3, value.encode("utf-8")
        elif type(value) is bytes:
            kind, body = 4, value
        else:
            raise WitnessError("unsupported SQLite type in Host GC digest")
        md.update(bytes([kind]))
        field(body)
    return md.hexdigest()


def _rows(db: sqlite3.Connection, table: str) -> list[dict[str, Any]]:
    columns = [row[1] for row in db.execute(f'PRAGMA table_info("{table}")')]
    if not columns:
        return []
    return [dict(zip(columns, values)) for values in db.execute(f'SELECT * FROM "{table}"')]


def _hash(value: Any) -> bool:
    return type(value) is str and HASH.fullmatch(value) is not None


def _exact(value: Any, fields: set[str]) -> None:
    require(type(value) is dict and value.keys() == fields)


def _terminal(row: dict[str, Any], states: set[str]) -> None:
    require(row["state"] in states and integer(row["created_unix_ms"], 1) and
            integer(row["updated_unix_ms"], row["created_unix_ms"]) and
            integer(row["terminal_unix_ms"], row["created_unix_ms"]) and
            row["terminal_unix_ms"] <= row["updated_unix_ms"] and type(row["pin_matches"]) is int and row["pin_matches"] == 0)


def validate_event(event: dict[str, Any]) -> None:
    _exact(event, EVENT_FIELDS)
    require(type(event["format_version"]) is int and type(event["row_digest_version"]) is int and
        event["format_version"] == 1 and event["row_digest_version"] == 1 and
        event["eligibility"] == "reverse-gate-terminal-unpinned-oldest-prefix-v1" and
        event["pin_policy"] == "transaction-current-host-derived-v1")
    for key in EVENT_FIELDS - {"format_version", "row_digest_version", "eligibility", "pin_policy",
            "host_lineage_sha256", "ownership_row_sha256", "artifact_lifecycle_row_sha256",
            "bundles", "transaction_pins", "retained_original_command_min", "retained_original_effect_min"}:
        require(integer(event[key]))
    require(event["recorded_unix_ms"] > 0 and event["retain_until_unix_ms"] == event["recorded_unix_ms"] + WINDOW_MS and
        event["predecessor_generation"] > 0 and event["candidate_generation"] == event["predecessor_generation"] + 1)
    for key in ("host_lineage_sha256", "ownership_row_sha256", "artifact_lifecycle_row_sha256"):
        require(_hash(event[key]))
    bundles, pins = event["bundles"], event["transaction_pins"]
    require(type(bundles) is list and 1 <= len(bundles) <= 256 and
        len(bundles) == event["removed_command_count"] and type(pins) is list and
        len(pins) == event["transaction_pin_count"] and len(pins) <= 2304 * 5)
    commands, effects, order = set(), set(), []
    command_max = effect_max = 0
    for bundle in bundles:
        _exact(bundle, BUNDLE_FIELDS)
        _terminal(bundle, COMMAND_TERMINAL)
        cid = bundle["identity_sha256"]
        require(_hash(cid) and cid not in commands and _hash(bundle["row_sha256"]) and
            _hash(bundle["manifest_row_sha256"]) and integer(bundle["expires_unix_ms"], bundle["created_unix_ms"] + 1))
        commands.add(cid)
        order.append(bundle["created_unix_ms"])
        command_max = max(command_max, bundle["created_unix_ms"])
        members = bundle["effects"]
        require(type(members) is list and integer(bundle["manifest_effect_count"]) and
            len(members) == bundle["manifest_effect_count"] and len(members) <= 2048)
        for ordinal, effect in enumerate(members, 1):
            _exact(effect, EFFECT_FIELDS)
            _terminal(effect, EFFECT_TERMINAL)
            eid = effect["identity_sha256"]
            require(_hash(eid) and eid not in effects and effect["command_identity_sha256"] == cid and
                type(effect["ordinal"]) is int and effect["ordinal"] == ordinal and _hash(effect["row_sha256"]))
            effects.add(eid)
            effect_max = max(effect_max, effect["created_unix_ms"])
    require(order == sorted(order) and len(effects) <= 2048 and len(effects) == event["removed_effect_count"] and
        command_max == event["removed_command_cutoff"] and effect_max == event["removed_effect_cutoff"])
    for kind, maximum in (("command", command_max), ("effect", effect_max)):
        require(event[f"after_{kind}_floor"] == max(event[f"before_{kind}_floor"], maximum))
        retained = event[f"retained_original_{kind}_min"]
        require(retained is None or integer(retained, event[f"after_{kind}_floor"] + 1))
        require(event[f"removed_{kind}_count"] <= event[f"predecessor_{kind}_count"] <= (256 if kind == "command" else 2048))
        require(event[f"predecessor_{kind}_count"] - event[f"removed_{kind}_count"] <=
            event[f"candidate_{kind}_count"] <= (256 if kind == "command" else 2048))
    unique_pins = set()
    for pin in pins:
        _exact(pin, {"reason", "target_kind", "identity_sha256"})
        require(pin["reason"] in PIN_REASONS and pin["target_kind"] in {"command", "effect"} and _hash(pin["identity_sha256"]))
        item = (pin["reason"], pin["target_kind"], pin["identity_sha256"])
        require(item not in unique_pins and pin["identity_sha256"] not in (commands if pin["target_kind"] == "command" else effects))
        unique_pins.add(item)


def _json(payload: bytes) -> dict[str, Any]:
    def pairs(items: list[tuple[str, Any]]) -> dict[str, Any]:
        result = {}
        for key, value in items:
            require(key not in result)
            result[key] = value
        return result
    try:
        value = json.loads(payload.decode("utf-8"), object_pairs_hook=pairs,
            parse_constant=lambda _: (_ for _ in ()).throw(WitnessError("invalid Host GC witness JSON")))
        validate_event(value)
        return value
    except (UnicodeError, ValueError, TypeError, KeyError, RecursionError):
        raise WitnessError("invalid Host GC witness JSON or event") from None


def projection(db: sqlite3.Connection, retention_key) -> dict[str, Any]:
    # platform_meta.schema_version is the logical aggregate format (currently1),
    # not Android SQLiteOpenHelper's physical schema. Capture the database's
    # actual persisted PRAGMA separately; a JSON logical counter is no substitute.
    physical_version = db.execute("PRAGMA user_version").fetchone()[0]
    require(integer(physical_version))
    meta = _rows(db, "platform_meta")
    require(len(meta) == 1)
    lineage = identity_digest(meta[0]["host_lineage"])
    bundles = {}
    commands = _rows(db, "host_commands")
    effects = _rows(db, "host_command_effects")
    manifests = _rows(db, "host_command_effect_manifests")
    for command in commands:
        cid = identity_digest(command["logical_id"])
        require(cid not in bundles)
        members = [effect for effect in effects if effect["command_logical_id"] == command["logical_id"]]
        members.sort(key=lambda effect: effect["command_ordinal"])
        manifest = [item for item in manifests if item["command_logical_id"] == command["logical_id"]]
        facts = {"identity_sha256": cid, "row_sha256": row_digest("host_commands", command),
            **{key: command.get(key) for key in ("state", "created_unix_ms", "updated_unix_ms", "expires_unix_ms", "terminal_unix_ms")},
            "pin_matches": 0, "manifest_row_sha256": row_digest("host_command_effect_manifests", manifest[0]) if len(manifest) == 1 else None,
            "manifest_effect_count": manifest[0].get("effect_count") if len(manifest) == 1 else None, "effects": []}
        keys = {"host_commands": [retention_key(command["logical_id"])],
            "host_command_effect_manifests": [retention_key(command["logical_id"])], "host_command_effects": []}
        closure = len(manifest) == 1 and manifest[0].get("last_ordinal") == len(members)
        for item in members:
            facts["effects"].append({"identity_sha256": identity_digest(item["effect_id"]), "command_identity_sha256": cid,
                "ordinal": item["command_ordinal"], "row_sha256": row_digest("host_command_effects", item),
                **{key: item.get(key) for key in ("state", "created_unix_ms", "updated_unix_ms", "terminal_unix_ms")}, "pin_matches": 0})
            keys["host_command_effects"].append(retention_key(item["effect_id"]))
        for item in members + manifest:
            closure &= all(item.get("command_" + field) == command[field] for field in
                ("operation", "payload_fingerprint", "created_unix_ms", "expires_unix_ms"))
        bundles[cid] = {"facts": facts, "retention_keys": keys, "closure": bool(closure)}
    witnesses, total, versions = {}, 0, set()
    table_present = bool(db.execute("SELECT 1 FROM sqlite_master WHERE type='table' AND name=?", (TABLE,)).fetchone())
    if table_present:
        count, stored_bytes = db.execute(f"SELECT count(*), coalesce(sum(payload_bytes), 0) FROM {TABLE}").fetchone()
        require(integer(count) and count <= MAX_EVENTS and integer(stored_bytes) and stored_bytes <= MAX_BYTES)
    witness_rows = _rows(db, TABLE)
    require(len(witness_rows) <= MAX_EVENTS)
    for stored in sorted(witness_rows, key=lambda row: row["event_id"]):
        payload = stored["payload"]
        require(type(payload) is bytes and 1 <= len(payload) <= MAX_EVENT_BYTES and
            type(stored["payload_bytes"]) is int and stored["payload_bytes"] == len(payload) and
            hashlib.sha256(payload).hexdigest() == stored["payload_sha256"])
        total += len(payload)
        require(total <= MAX_BYTES)
        event = _json(payload)
        for field in ("format_version", "recorded_unix_ms", "retain_until_unix_ms", "host_lineage_sha256",
                      "predecessor_generation", "candidate_generation"):
            require(type(stored[field]) is type(event[field]) and stored[field] == event[field])
        require(integer(stored["event_id"], 1) and event["host_lineage_sha256"] == lineage and
            event["candidate_generation"] <= meta[0]["host_generation"] and event["candidate_generation"] not in versions)
        versions.add(event["candidate_generation"])
        # event_id may be reused after all expired rows are deleted; the real
        # immutable identity is the schema's (lineage, candidate generation).
        witnesses[str(event["candidate_generation"])] = {"row_sha256": row_digest(TABLE, stored),
            "payload_sha256": stored["payload_sha256"], "payload_bytes": len(payload), "event": event}
    context = {}
    for table in ("host_lifecycle_ownership", "artifact_lifecycle_state"):
        rows = _rows(db, table)
        context[table] = row_digest(table, rows[0]) if len(rows) == 1 else None
    return {"format_version": 1, "row_digest_version": 1, "native_lineage_sha256": lineage,
        "physical_database_version": physical_version,
        "context_row_sha256": context,
        "bundles": bundles, "witness_table_present": table_present, "witnesses": witnesses}


def allowed_gc(before: dict[str, Any], after: dict[str, Any]) -> dict[str, set[str]]:
    """Return only original retention keys precisely covered by actual after events."""
    old, new = before["host_gc"], after["host_gc"]
    require(old["format_version"] == new["format_version"] == 1 and old["row_digest_version"] == new["row_digest_version"] == 1 and
        old["native_lineage_sha256"] == new["native_lineage_sha256"])
    require(integer(old.get("physical_database_version")) and integer(new.get("physical_database_version")) and
        new["physical_database_version"] >= old["physical_database_version"])
    if old["witness_table_present"]:
        require(new["witness_table_present"])
    # Equal expiry is still protected. Identity reuse/mutation is never permitted.
    for key, witness in old["witnesses"].items():
        current = new["witnesses"].get(key)
        if current is not None:
            require(current == witness)
        else:
            require(witness["event"]["retain_until_unix_ms"] < after["captured_unix_ms"])
    allowed = {table: set() for table in HISTORY_TABLES}
    old_meta, new_meta = (item["metadata_counters"]["host"] for item in (before, after))
    missing = {cid for cid, bundle in old["bundles"].items() if
        bundle["retention_keys"]["host_commands"][0] not in after["host_history"]["host_commands"]["rows"]}
    if not missing:
        return allowed
    require(new["witness_table_present"] and new["physical_database_version"] >= 12)
    consumed = set()
    events = sorted(new["witnesses"].values(), key=lambda row: row["event"]["candidate_generation"])
    last_time = before["captured_unix_ms"]
    floors = {kind: old_meta[field] for kind, field in
        (("command", "dedupe_floor_unix_ms"), ("effect", "effect_history_floor_unix_ms"))}
    for witness in events:
        event = witness["event"]
        validate_event(event)
        if event["candidate_generation"] <= old_meta["host_generation"]:
            continue
        require(event["host_lineage_sha256"] == old["native_lineage_sha256"] and
            old_meta["host_generation"] <= event["predecessor_generation"] < event["candidate_generation"] <= new_meta["host_generation"] and
            last_time <= event["recorded_unix_ms"] <= after["captured_unix_ms"] <= event["retain_until_unix_ms"])
        last_time = event["recorded_unix_ms"]
        for kind, field in (("command", "dedupe_floor_unix_ms"), ("effect", "effect_history_floor_unix_ms")):
            require(floors[kind] == event[f"before_{kind}_floor"] and event[f"after_{kind}_floor"] <= new_meta[field])
            floors[kind] = event[f"after_{kind}_floor"]
        if event["predecessor_generation"] == old_meta["host_generation"]:
            require(event["ownership_row_sha256"] == old["context_row_sha256"]["host_lifecycle_ownership"] and
                event["artifact_lifecycle_row_sha256"] == old["context_row_sha256"]["artifact_lifecycle_state"] and
                event["predecessor_command_count"] == len(old["bundles"]) and
                event["predecessor_effect_count"] == sum(len(item["facts"]["effects"]) for item in old["bundles"].values()))
        removed = {item["identity_sha256"] for item in event["bundles"]}
        require(not (removed & consumed))
        if event["predecessor_generation"] == old_meta["host_generation"]:
            require(removed <= old["bundles"].keys())
            retained = [item["facts"] for cid, item in old["bundles"].items() if cid not in removed]
            require(event["retained_original_command_min"] == min(
                (item["created_unix_ms"] for item in retained), default=None) and
                event["retained_original_effect_min"] == min(
                (effect["created_unix_ms"] for item in retained for effect in item["effects"]), default=None))
        if event["candidate_generation"] == new_meta["host_generation"]:
            require(event["candidate_command_count"] == len(after["host_history"]["host_commands"]["rows"]) and
                event["candidate_effect_count"] == len(after["host_history"]["host_command_effects"]["rows"]))
        for cid, original in old["bundles"].items():
            if cid in consumed:
                continue
            facts = original["facts"]
            require((facts["created_unix_ms"] <= event["removed_command_cutoff"]) == (cid in removed))
            if cid not in removed:
                require(all(item["created_unix_ms"] > event["after_effect_floor"] for item in facts["effects"]))
        for bundle in event["bundles"]:
            cid = bundle["identity_sha256"]
            original = old["bundles"].get(cid)
            if original is None:
                continue # No before-row disappearance exception for later commands.
            require(cid in missing and original["closure"] and bundle == original["facts"])
            # Entire original bundle must actually be gone; partial deletion and
            # effect identity rebinding cannot be justified by any witness.
            require(cid not in new["bundles"])
            for table, keys in original["retention_keys"].items():
                require(all(key not in after["host_history"][table]["rows"] for key in keys))
                allowed[table].update(keys)
        consumed.update(removed)
    require(missing <= consumed)
    require(floors["command"] == new_meta["dedupe_floor_unix_ms"] and
        floors["effect"] == new_meta["effect_history_floor_unix_ms"])
    return allowed
