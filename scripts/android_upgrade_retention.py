#!/usr/bin/env python3
"""Capture and verify a no-clear Android Debug upgrade's retained configuration.

Run capture before `adb install -r` and verify after the new app has successfully
initialized (AndroidUpgradeRetentionInstrumentedTest). Both commands first require
this package's main/auxiliary processes, services and instrumentation to be absent;
their force-stop is limited to that already idle target for a coherent copy.
They never uninstall, clear, downgrade,
restore, or install an APK. Output contains hashes/counts, never YAML or URLs.
The explicit verify-runtime mode checks same-APK runtime retention with unchanged
Core schema; it is not an upgrade proof and uses all the same data protections.
Optional --private-archive-out preserves the same validated private tar, with
exclusive creation and mode0600, before strict verification. A failed verify
still fails and does not write --out. Keep that archive private. Paired archives
close the raw-baseline gap, not transaction-local commit/pin/GC witness gaps.

Evidence v4 adds exact Core terminal-GC witnesses; v3 Host GC rules remain.
Evidence preserves BEFORE identities and immutable contents, not whole-table
equality: new rows/columns and increasing schemas/generations are permitted.
Open Host/Core command leases, process owners, tunnel sessions, artifact caches,
recovery checkpoints and derived decision/DNS/learning caches are housekeeping,
not editing data or authority. Existing terminal receipts and runtime-history
rows remain protected. Even a production retention/GC floor does not prove that
an individual missing row was legitimately evicted: this gate fails closed on
any disappearance unless an exact same-transaction GC witness covers the original
protected bytes: format-1 Host bundles, or fresh format-4 Core expired terminal
receipts. A Core floor alone never grants an exception. The independent verifier binds actual
typed SQLite row digests, membership, lineage/generation, floors, pins, prefix and
the seven-day evidence window, and captures SQLite PRAGMA user_version separately
from the logical Host aggregate format. Counts or floors alone are never an exemption.
Old v2 evidence remains strict; v3 retains only its original Host exception.
Neither can gain Core GC exceptions retroactively or repair a failed experiment.
Authority exceptions are only legacy persistent enabled/disabled -> needs_review,
temporary active -> expired at its unchanged deadline, and active grants ->
needs_review with the exact recovery reason. No exception grants or reactivates.
"""
from __future__ import annotations

import argparse
import hashlib
import json
import os
from pathlib import Path
import re
import secrets
import sqlite3
import subprocess
import tarfile
import tempfile
import time
from typing import Any

try:
    from scripts.android_instrumentation_quiet import QuietError, assert_target_absent
except ModuleNotFoundError:
    from android_instrumentation_quiet import QuietError, assert_target_absent

try:
    from scripts.android_host_gc_witness import WitnessError, projection as gc_projection, allowed_gc
except ModuleNotFoundError: # Direct invocation: python3 scripts/android_upgrade_retention.py
    from android_host_gc_witness import WitnessError, projection as gc_projection, allowed_gc

try:
    from scripts.android_core_gc_witness import CoreGCError, projection as core_gc_projection, allowed_gc as allowed_core_gc
except ModuleNotFoundError:
    from android_core_gc_witness import CoreGCError, projection as core_gc_projection, allowed_gc as allowed_core_gc

PACKAGE = "app.netpilot.android"
MAX_ARCHIVE = 512 * 1024 * 1024
EVIDENCE_VERSION = 4
PRIVATE_DOCUMENTS = {
    "rule_documents": "netpilot-rule-drafts/documents.pb",
    "target_intent": "netpilot-target-intent/intent.pb",
}
# Stable admission identity is separate from mutable recovery/execution state.
CORE_COMMAND_IDENTITY = ("logical_id", "operation", "fingerprint", "payload_sha256", "payload",
                         "created_unix_ms", "expires_unix_ms", "dedupe_until_unix_ms",
                         "reservation_lineage", "reservation_generation")
CORE_RECEIPT_IDENTITY = ("state", "terminal_lineage", "terminal_generation", "completed_unix_ms",
                         "error_code", "error_message", "result", "result_sha256", "migrated_profile_source_name")
HOST_COMMAND_IDENTITY = ("logical_id", "operation", "payload_fingerprint", "canonical_payload",
                         "created_unix_ms", "expires_unix_ms")
HOST_EFFECT_IDENTITY = ("effect_id", "command_logical_id", "command_ordinal", "command_operation",
                        "command_payload_fingerprint", "command_created_unix_ms",
                        "command_expires_unix_ms", "kind", "created_unix_ms")
COMMAND_TERMINAL = {"committed", "rejected_terminal", "outcome_evicted", "expired"}
EFFECT_TERMINAL = {"succeeded", "failed_terminal", "cancelled"}
AUTHORITY_STATES = {
    "grant": {"active", "needs_review", "revoked", "expired", "imported_pending_review"},
    "persistent": {"enabled", "disabled", "needs_review", "revoked"},
    "temporary": {"active", "revoked", "expired", "invalidated"},
}


class RetentionError(RuntimeError):
    pass


def digest(value: Any) -> str:
    return hashlib.sha256(json.dumps(value, sort_keys=True, separators=(",", ":"), ensure_ascii=False).encode()).hexdigest()


def configuration_projection(business: dict[str, Any]) -> dict[str, Any]:
    profiles = {}
    for profile_id, stored in business.get("profiles", {}).items():
        profile = stored["profile"]
        profiles[profile_id] = {
            "profile": profile,
            "content_ref": stored["content_ref"],
            "subscription": stored.get("subscription"), "history": stored.get("history") or [],
            "repair_inputs": stored.get("repair_inputs"),
            "transfer_controls": stored.get("transfer_controls"),
            "updated_at": stored.get("updated_at"),
        }
    return {"last_profile_id": business.get("last_profile_id"), "profiles": profiles,
            "routing_policy": business.get("routing_policy") or {},
            "rule_overlays": business.get("rule_overlays") or {},
            "app_vpn_scopes": business.get("app_vpn_scopes") or {}}


def hashed_map(values: dict[str, Any]) -> dict[str, str]:
    return {digest(key): digest(value) for key, value in values.items()}


def protected_configuration(projection: dict[str, Any], business: dict[str, Any]) -> dict[str, Any]:
    return {"last_profile_sha256": digest(projection["last_profile_id"]),
            "policy_authority_sha256": digest(business.get("routing_policy_authority")),
            **{key: hashed_map(projection[key]) for key in
               ("profiles", "routing_policy", "rule_overlays", "app_vpn_scopes")}}


def private_documents(root: Path) -> dict[str, Any]:
    result = {}
    for key, relative in PRIVATE_DOCUMENTS.items():
        path = root / "no_backup" / relative
        if path.is_symlink() or (path.exists() and not path.is_file()):
            raise RetentionError("a protected private document is not a regular file")
        sentinel = {"state": "absent"}
        if path.is_file():
            sentinel = {"state": "present", "size_bytes": path.stat().st_size,
                        "content_sha256": hashlib.sha256(path.read_bytes()).hexdigest()}
        result[key] = {"state": sentinel["state"], "sentinel_sha256": digest(sentinel)}
    return result


def protected_collection(value: Any, kind: str) -> dict[str, Any]:
    if value is None:
        return {"present": False, "rows": {}, "migration": {}}
    for counter in ("schema_version", "epoch", "clock_unix_ms"):
        if not isinstance(value.get(counter), int) or value[counter] < 0:
            raise RetentionError("protected authority metadata is invalid")
    rows = {}
    for stored in value.get("slots" if kind == "grant" else "records", []):
        if stored.get("state") not in AUTHORITY_STATES[kind] or any(
                not isinstance(stored.get(name), int) or stored[name] < 0 for name in
                ("revision", "changed_at_unix_ms")):
            raise RetentionError("protected authority transition metadata is invalid")
        scoped = stored.get("scoped")
        record = scoped if scoped is not None else stored.get("record")
        expires = (record or {}).get("expires_at_unix_ms", 0)
        if not isinstance(expires, int) or expires < 0:
            raise RetentionError("protected authority deadline is invalid")
        if kind == "grant":
            identity = [stored["profile_id"], stored["scope_sha256"]]
        else:
            identity = (record or {}).get("record_id" if kind == "temporary" else "id")
            if not identity:
                raise RetentionError("a protected authority record has no identity")
        key = digest(identity)
        if key in rows:
            raise RetentionError("protected authority identities are duplicated")
        # NativeBinding is a current-source observation, never immutable consent.
        immutable = {name: digest(body) for name, body in stored.items() if name not in
                     {"state", "revision", "changed_at_unix_ms", "reason", "native_binding",
                      "recent_uses", "scoped_recent_uses"}}
        uses = {}
        for name in ("recent_uses", "scoped_recent_uses"):
            for use in stored.get(name, []):
                use_key = digest([name, use.get("attempt_reference", use.get("attempt_id", digest(use)))])
                if use_key in uses:
                    raise RetentionError("protected use identities are duplicated")
                uses[use_key] = digest(use)
        rows[key] = {"immutable": immutable, "uses": uses, "scoped": scoped is not None,
                     "state": stored["state"], "revision": stored["revision"],
                     "changed_at_unix_ms": stored["changed_at_unix_ms"],
                     "reason_sha256": digest(stored.get("reason")),
                     "expires_at_unix_ms": expires}
    migration = value.get("migration", {})
    return {"present": True, "schema_version": value["schema_version"],
            "epoch": value["epoch"], "clock_unix_ms": value["clock_unix_ms"], "rows": rows,
            "migration": hashed_map(migration),
            "legacy_pending_only": all(item.get("state") == "pending_review" and
                item.get("reason") == "legacy_intent_requires_explicit_scope_review" for item in migration.values())}


def sqlite_hash(value: Any) -> str:
    # Preserve SQLite type as well as bytes, without exporting any plaintext.
    return digest(["blob", hashlib.sha256(value).hexdigest()]) if isinstance(value, bytes) else digest(value)


def table_projection(db: sqlite3.Connection, table: str, identities: tuple[str, ...],
                     immutable: tuple[str, ...] | None = None,
                     terminal_states: set[str] | None = None,
                     counters: tuple[str, ...] = ()) -> dict[str, Any]:
    if not db.execute("SELECT 1 FROM sqlite_master WHERE type='table' AND name=?", (table,)).fetchone():
        return {"present": False, "rows": {}}
    columns = [row[1] for row in db.execute(f'PRAGMA table_info("{table}")')]
    required = set(identities + (immutable or ())) | ({"state"} if terminal_states else set())
    if not required.issubset(columns):
        raise RetentionError("a protected SQLite table has an incomplete schema")
    rows = {}
    for values in db.execute(f'SELECT * FROM "{table}"'):
        row = dict(zip(columns, values))
        key = digest([sqlite_hash(row[name]) for name in identities])
        if key in rows:
            raise RetentionError("protected SQLite identities are duplicated")
        fields = {name: sqlite_hash(row[name]) for name in immutable or columns}
        receipt = {name: sqlite_hash(value) for name, value in row.items()} if (
            terminal_states and row["state"] in terminal_states) else {}
        counter_values = {name: row[name] for name in counters if name in row}
        if any(not isinstance(value, int) or value < 0 for value in counter_values.values()):
            raise RetentionError("protected history counters are invalid")
        rows[key] = {"immutable": fields, "receipt": receipt, "counters": counter_values}
    return {"present": True, "rows": rows}


def core_history_projection(db: sqlite3.Connection) -> dict[str, Any]:
    tables = {}
    for table, key in (("runtime_history_observations", ("record_key",)),
                       ("runtime_history_metric_samples", ("record_key",)),
                       ("runtime_history_changes", ("profile_id", "ordinal"))):
        tables[table] = table_projection(db, table, key)
    # Core installed/superseded generations identify checkpoint versions, not
    # issued commands. Pending Running -> Reserved normalization may rewrite
    # them and discard obsolete pending versions. Keep the original logical ID,
    # admission bytes, and every terminal receipt across current/history instead.
    journal = {"present": False, "rows": {}}
    for table in ("core_mutation_journal", "core_mutation_journal_history"):
        projection = table_projection(db, table, ("logical_id",),
                                      CORE_COMMAND_IDENTITY, COMMAND_TERMINAL)
        journal["present"] |= projection["present"]
        for key, row in projection["rows"].items():
            receipt = row["receipt"]
            for column in ("superseded_generation", "installed_generation"):
                receipt.pop(column, None)
            # Added schema columns must not change an original receipt's key.
            receipt_key = digest({name: receipt[name] for name in CORE_RECEIPT_IDENTITY if name in receipt})
            row["receipt"] = {receipt_key: receipt} if receipt else {}
            previous = journal["rows"].get(key)
            if previous is not None:
                if previous["immutable"] != row["immutable"]:
                    raise RetentionError("a retained journal identity has conflicting contents")
                previous["receipt"].update(row["receipt"])
            else:
                journal["rows"][key] = row
    tables["core_mutation_journal"] = journal
    tables["runtime_history_profiles"] = table_projection(db, "runtime_history_profiles", ("profile_id",),
                                                        ("profile_id",), counters=("change_sequence",))
    tables["runtime_history_meta"] = table_projection(db, "runtime_history_meta", ("singleton",),
                                                    ("database_id", "lineage"))
    return tables


def host_history_projection(db: sqlite3.Connection) -> dict[str, Any]:
    return {"host_commands": table_projection(db, "host_commands", ("logical_id",), HOST_COMMAND_IDENTITY, COMMAND_TERMINAL),
            "host_command_effects": table_projection(db, "host_command_effects", ("effect_id",), HOST_EFFECT_IDENTITY,
                                                     EFFECT_TERMINAL, ("attempt",)),
            "host_command_effect_manifests": table_projection(db, "host_command_effect_manifests", ("command_logical_id",),
                ("command_logical_id", "command_operation", "command_payload_fingerprint",
                 "command_created_unix_ms", "command_expires_unix_ms"), counters=("effect_count", "last_ordinal"))}


def metadata_projection(db: sqlite3.Connection, table: str, counters: tuple[str, ...]) -> dict[str, Any]:
    columns = {row[1] for row in db.execute(f'PRAGMA table_info("{table}")')}
    names = tuple(name for name in counters if name in columns)
    if not names:
        return {}
    row = db.execute(f'SELECT {", ".join(names)} FROM "{table}" WHERE singleton=1').fetchone()
    if row is None:
        raise RetentionError("a retained SQLite metadata row is missing")
    if any(not isinstance(value, int) or value < 0 for value in row):
        raise RetentionError("retained SQLite metadata counters are invalid")
    return dict(zip(names, row))


def unpack_private_snapshot(archive: Path, destination: Path) -> None:
    with tarfile.open(archive) as stream:
        total = 0
        for member in stream:
            path = Path(member.name)
            if not path.parts or path.is_absolute() or ".." in path.parts or path.parts[0] != "no_backup":
                raise RetentionError("private snapshot contains an invalid path")
            if member.isdir():
                (destination / path).mkdir(parents=True, exist_ok=True, mode=0o700)
                continue
            if not member.isfile():
                raise RetentionError("private snapshot contains a non-regular file")
            total += member.size
            if total > MAX_ARCHIVE:
                raise RetentionError("private snapshot exceeds the supported size")
            output = destination / path
            output.parent.mkdir(parents=True, exist_ok=True, mode=0o700)
            body = stream.extractfile(member)
            if body is None:
                raise RetentionError("private snapshot member has no data")
            with output.open("xb") as target:
                os.chmod(output, 0o600)
                while chunk := body.read(1024 * 1024):
                    target.write(chunk)


def read_projection(root: Path) -> dict[str, Any]:
    core_dir = root / "no_backup" / "netpilot"
    core_db = core_dir / "netpilot-runtime-history.sqlite3"
    host_db = root / "no_backup" / "netpilot-platform-state-v1.db"
    with sqlite3.connect(f"{core_db.as_uri()}?mode=ro", uri=True) as db:
        if db.execute("PRAGMA quick_check").fetchone() != ("ok",):
            raise RetentionError("Core SQLite integrity check failed")
        row = db.execute("SELECT payload FROM core_business_state WHERE singleton=1").fetchone()
        if row is None:
            raise RetentionError("Core business projection is unavailable")
        business = json.loads(row[0])
        schema, lineage = db.execute("SELECT state_schema, lineage FROM core_state_meta WHERE singleton=1").fetchone()
        if not isinstance(schema, int) or schema <= 0:
            raise RetentionError("retained Core schema is invalid")
        core_history = core_history_projection(db)
        try:
            core_gc = core_gc_projection(db, lambda value: digest([sqlite_hash(value)]),
                lambda row: digest({name: sqlite_hash(row[name]) for name in CORE_RECEIPT_IDENTITY if name in row}))
        except CoreGCError as error:
            raise RetentionError(str(error)) from None
        core_counters = metadata_projection(db, "core_state_meta", ("storage_schema", "generation",
            "mutation_journal_generation", "mutation_dedupe_floor_unix_ms"))
        history_counters = metadata_projection(db, "runtime_history_meta", ("storage_schema", "generation")) if (
            core_history["runtime_history_meta"]["present"]) else {}
        core_identity = table_projection(db, "core_state_meta", ("singleton",), ("database_id", "lineage"))
    projection = configuration_projection(business)
    profiles = projection["profiles"]
    if not profiles:
        raise RetentionError("upgrade fixture must contain at least one existing profile")
    for stored in business["profiles"].values():
        references = [stored["content_ref"]] + [item["backup_ref"] for item in stored.get("history", [])]
        for reference in references:
            sha = reference["content_sha256"].removeprefix("sha256:")
            if not re.fullmatch(r"[0-9a-f]{64}", sha):
                raise RetentionError("profile content reference is invalid")
            blob = core_dir / "profile-content" / "blobs" / (sha + ".blob")
            if not blob.is_file():
                raise RetentionError("a retained profile content blob is missing")
            body = blob.read_bytes()
            if len(body) != reference["content_size_bytes"] or hashlib.sha256(body).hexdigest() != sha:
                raise RetentionError("a retained profile body differs from its content reference")
    with sqlite3.connect(f"{host_db.as_uri()}?mode=ro", uri=True) as db:
        if db.execute("PRAGMA quick_check").fetchone() != ("ok",):
            raise RetentionError("Host SQLite integrity check failed")
        preferences = db.execute("SELECT language_tag, smart_routing, quick_settings_hint_acknowledged FROM platform_preferences WHERE singleton=1").fetchone()
        if preferences is None:
            raise RetentionError("Host UI preferences are unavailable")
        # Pre-v14 digests cover the legacy default (automatic checks enabled).
        # A saved opt-out must survive upgrades without invalidating old proofs.
        if db.execute("PRAGMA user_version").fetchone()[0] >= 14:
            flag = db.execute("SELECT startup_self_test_disabled FROM platform_preferences WHERE singleton=1").fetchone()
            if flag not in ((0,), (1,)):
                raise RetentionError("invalid startup check preference")
            if flag == (1,):
                preferences += ("startup_self_test_disabled",)
        host_identity = db.execute("SELECT host_lineage FROM platform_meta WHERE singleton=1").fetchone()
        handoff = db.execute("SELECT state, legacy_smart_routing, legacy_preferences_generation, "
                            "legacy_host_lineage, legacy_host_generation, core_mutation_logical_id, "
                            "core_state_lineage, core_state_generation, adoption_witness_sha256 "
                            "FROM routing_policy_handoff WHERE singleton=1").fetchone()
        if host_identity is None or handoff is None:
            raise RetentionError("Host identity or routing-policy handoff is unavailable")
        host_history = host_history_projection(db)
        host_counters = metadata_projection(db, "platform_meta", ("schema_version", "host_generation",
            "dedupe_floor_unix_ms", "effect_history_floor_unix_ms"))
        preference_counters = metadata_projection(db, "platform_preferences", ("generation",))
        try:
            host_gc = gc_projection(db, lambda identity: digest([sqlite_hash(identity)]))
        except WitnessError as error:
            raise RetentionError(str(error)) from None
    return {"evidence_version": EVIDENCE_VERSION, "captured_unix_ms": time.time_ns() // 1_000_000,
            "core_schema": schema, "lineage_sha256": digest(lineage),
            "configuration_sha256": digest(projection), "preferences_sha256": digest(preferences),
            "host_lineage_sha256": digest(host_identity),
            "routing_policy_handoff_sha256": digest(handoff),
            "protected_configuration": protected_configuration(projection, business),
            "private_documents": private_documents(root), "core_identity": core_identity, "core_gc": core_gc,
            "core_history": core_history, "host_history": host_history, "host_gc": host_gc,
            "metadata_counters": {"core": core_counters, "history": history_counters,
                                  "host": host_counters, "preferences": preference_counters},
            "protected_authority": {kind: protected_collection(business.get(field), kind) for kind, field in
                (("grant", "enhancement_grants"), ("persistent", "runtime_persistent_repairs"),
                 ("temporary", "runtime_temporary_target_routes"))},
            "profile_count": len(profiles),
            "rule_count": sum(len(items or []) for items in projection["rule_overlays"].values()),
            "profile_bodies_verified": True}


def run_adb(adb: str, serial: str, *arguments: str, timeout: int = 60) -> bytes:
    result = subprocess.run([adb, "-s", serial, *arguments], capture_output=True, timeout=timeout)
    if result.returncode != 0:
        # Device errors may contain path/config values. Keep the report secret-safe.
        raise RetentionError(f"adb operation failed: {arguments[0]}")
    return result.stdout


def fresh_destination(path: Path, *, create_parents: bool = False) -> tuple[int, str]:
    """Pin a real directory chain; never follow symlinks or replace a leaf."""
    if ".." in path.parts or path.name in ("", ".", ".."):
        raise RetentionError("evidence destination contains an invalid path")
    absolute = path.absolute()
    directory = os.open("/", os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW)
    try:
        for part in absolute.parts[1:-1]:
            try:
                next_directory = os.open(part, os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW, dir_fd=directory)
            except FileNotFoundError:
                if not create_parents:
                    raise RetentionError("private archive destination parent must already exist") from None
                os.mkdir(part, mode=0o700, dir_fd=directory)
                next_directory = os.open(part, os.O_RDONLY | os.O_DIRECTORY | os.O_NOFOLLOW, dir_fd=directory)
            os.close(directory)
            directory = next_directory
        try:
            os.stat(absolute.name, dir_fd=directory, follow_symlinks=False)
        except FileNotFoundError:
            return directory, absolute.name
        raise RetentionError("evidence destination already exists")
    except BaseException:
        os.close(directory)
        raise


def archive_identity(archive: Path) -> dict[str, Any]:
    sha = hashlib.sha256()
    size = 0
    with archive.open("rb") as source:
        while chunk := source.read(1024 * 1024):
            size += len(chunk)
            if size > MAX_ARCHIVE:
                raise RetentionError("private snapshot exceeds the supported size")
            sha.update(chunk)
    if size == 0:
        raise RetentionError("private snapshot is empty")
    return {"sha256": sha.hexdigest(), "size_bytes": size}


def persist_private_archive(archive: Path, destination: tuple[int, str], expected: dict[str, Any]) -> None:
    # Stage through this pinned directory; publish via an exclusive hard link
    # only after copying exactly the same bytes that were validated/projected.
    directory, name = destination
    staging = ".netpilot-private-" + secrets.token_hex(16)
    fd = os.open(staging, os.O_WRONLY | os.O_CREAT | os.O_EXCL | os.O_NOFOLLOW, 0o600, dir_fd=directory)
    try:
        sha, size = hashlib.sha256(), 0
        with os.fdopen(fd, "wb") as output, archive.open("rb") as source:
            os.fchmod(output.fileno(), 0o600)
            while chunk := source.read(1024 * 1024):
                size += len(chunk)
                if size > MAX_ARCHIVE:
                    raise RetentionError("private snapshot exceeds the supported size")
                output.write(chunk); sha.update(chunk)
            output.flush(); os.fsync(output.fileno())
        if {"sha256": sha.hexdigest(), "size_bytes": size} != expected:
            raise RetentionError("validated private archive bytes changed before persistence")
        os.link(staging, name, src_dir_fd=directory, dst_dir_fd=directory, follow_symlinks=False)
        os.fsync(directory)
    finally:
        os.unlink(staging, dir_fd=directory)


def capture(adb: str, serial: str, private_archive_out: Path | None = None) -> dict[str, Any]:
    destination = fresh_destination(private_archive_out) if private_archive_out is not None else None
    try:
        # A private export is not permission to terminate a live target. This
        # target-only check deliberately does not reject another application's VPN.
        guard_out = private_archive_out.with_name(private_archive_out.name + '.target-quiet-' + secrets.token_hex(8)) if private_archive_out is not None else None
        try:
            assert_target_absent(adb, serial, guard_out)
        except QuietError as error:
            raise RetentionError('capture requires an already idle target: ' + str(error)) from None
        return _capture(adb, serial, destination)
    finally:
        if destination is not None:
            os.close(destination[0])


def _capture(adb: str, serial: str, destination: tuple[int, str] | None) -> dict[str, Any]:
    run_adb(adb, serial, "shell", "am", "force-stop", PACKAGE)
    package_path = run_adb(adb, serial, "shell", "pm", "path", PACKAGE).decode().strip()
    if not package_path.startswith("package:/") or "\n" in package_path:
        raise RetentionError("expected one installed base APK")
    apk_path = package_path.removeprefix("package:")
    if not re.fullmatch(r"/[A-Za-z0-9/._=+~-]+", apk_path):
        raise RetentionError("installed APK path is invalid")
    apk_hash = run_adb(adb, serial, "shell", "sha256sum", apk_path).decode().split()[0]
    if not re.fullmatch(r"[0-9a-f]{64}", apk_hash):
        raise RetentionError("installed APK checksum is invalid")
    with tempfile.TemporaryDirectory(prefix="netpilot-upgrade-private-") as temporary:
        root = Path(temporary)
        archive = root / "private.tar"
        with archive.open("wb") as output:
            os.chmod(archive, 0o600)
            result = subprocess.run([adb, "-s", serial, "exec-out", "run-as", PACKAGE,
                                     "tar", "-cf", "-", "no_backup"],
                                    stdout=output, stderr=subprocess.PIPE, timeout=60)
        if result.returncode != 0 or archive.stat().st_size > MAX_ARCHIVE:
            raise RetentionError("could not capture bounded private Debug data")
        identity = archive_identity(archive) if destination is not None else None
        unpack_private_snapshot(archive, root)
        evidence = read_projection(root)
        if destination is not None:
            persist_private_archive(archive, destination, identity)
            evidence["private_archive"] = identity
    return {"serial": serial, "installed_apk_sha256": apk_hash, **evidence}


def _owned_need(ok: bool, reason: str) -> None:
    if not ok:
        raise RetentionError("owned terminal capacity: " + reason)


def _owned_ref(ref: dict[str, Any]) -> bytes:
    _owned_need(isinstance(ref, dict) and set(ref) == {"path", "sha256", "bytes"}, "exact pinned reference required")
    path = Path(ref["path"])
    _owned_need(path.is_absolute() and path.is_file() and not path.is_symlink(), "regular absolute reference required")
    _owned_need(type(ref["bytes"]) is int and 0 < ref["bytes"] <= MAX_ARCHIVE,
                "bounded reference size required")
    with path.open("rb") as source:
        raw = source.read(ref["bytes"] + 1)
    _owned_need(len(raw) == ref["bytes"] and
                hashlib.sha256(raw).hexdigest() == ref["sha256"], "reference hash or size differs")
    return raw


def _owned_raw_slots(payload: bytes | str) -> tuple[dict[str, bytes], bytes]:
    # Same original SQL-byte comparison as the finite 30fb proof, not JSON reserialization.
    text = payload.decode() if isinstance(payload, bytes) else payload
    decoder = json.JSONDecoder()
    marker = '"enhancement_grants":'
    _owned_need(text.count(marker) == 1, "one original grant collection required")
    start = text.index(marker) + len(marker)
    _, end = decoder.raw_decode(text, start)
    section = text[start:end]
    _owned_need(section.count('"slots":') == 1, "one original slots array required")
    pos = section.index('"slots":') + len('"slots":')
    _owned_need(section[pos] == "[", "compact original slots required")
    first = pos; pos += 1; rows = {}
    while section[pos] != "]":
        slot, finish = decoder.raw_decode(section, pos)
        key = digest([slot["profile_id"], slot["scope_sha256"]])
        _owned_need(key not in rows, "duplicate original slot")
        rows[key] = section[pos:finish].encode()
        pos = finish
        _owned_need(section[pos] in ",]", "invalid original slots delimiter")
        if section[pos] == ",": pos += 1
    return rows, section[first:pos + 1].encode()


def _owned_snapshot(ref: dict[str, Any], expected: dict[str, Any]) -> dict[str, Any]:
    raw = _owned_ref(ref)
    _owned_need(expected.get("private_archive") == {"sha256": ref["sha256"], "size_bytes": ref["bytes"]},
                "archive is not the supplied original projection")
    with tempfile.TemporaryDirectory(prefix="owned-terminal-capacity-") as temporary:
        pinned = Path(temporary) / "original.tar"
        pinned.write_bytes(raw)
        pinned.chmod(0o600)
        root = Path(temporary) / "snapshot"
        root.mkdir(mode=0o700)
        unpack_private_snapshot(pinned, root)
        projection = read_projection(root)
        _owned_need(all(key == "captured_unix_ms" or value == expected.get(key)
                        for key, value in projection.items()), "archive projection differs")
        path = root / "no_backup/netpilot/netpilot-runtime-history.sqlite3"
        with sqlite3.connect(path.as_uri() + "?mode=ro", uri=True) as db:
            db.row_factory = sqlite3.Row
            payload = db.execute("SELECT payload FROM core_business_state WHERE singleton=1").fetchone()[0]
            lineage, generation = db.execute("SELECT lineage,generation FROM core_state_meta WHERE singleton=1").fetchone()
            journal = [dict(row) for row in db.execute("SELECT * FROM core_mutation_journal")]
    raw, array = _owned_raw_slots(payload)
    return {"business": json.loads(payload), "lineage": lineage, "generation": generation,
            "journal": journal, "raw": raw, "array": array}


def _owned_cycle_source(side: dict[str, Any], checkpoint: dict[str, Any], slot: dict[str, Any], *, identity: bool = False) -> dict[str, Any]:
    """Recover only this producer's omitted revision from original typed evidence.

    A retained SQL record is compared, never used to supply the missing source.
    Historical owner-cycle runs may lack the active slot and require the
    original Confirm wire/journal digest. Identity always requires its MATCH slot.
    """
    try:
        try:
            from scripts.targetlab.verify_scoped_authority_fair20_report import (
                Protocol, HistoricalPreVPNContinuityProtocol, HistoricalPreTCPConnectProtocol, HistoricalPrePacingProtocol, HistoricalPreContextProtocol, HistoricalPreStartupCheckProtocol, HistoricalPreHandshakeProtocol, HistoricalPreRaceSkipProtocol, HistoricalPreDirectFamilyProtocol, HistoricalPreSelectionDetailProtocol, HistoricalPreMonitorBatchProtocol, HistoricalPreTLSRaceProtocol,
                HistoricalPreLiveSelectorsProtocol, HistoricalPreSelectorOverridesProtocol, HistoricalPreRouteSourceProtocol, HistoricalPreTrustedLANSubscriptionProtocol, HistoricalPreSubscriptionCheckProtocol, HistoricalPreProfileIntroductionProtocol, HistoricalPreAddressLookupProtocol, HistoricalPreDraftMetadataProtocol, HistoricalPreReceiptProtocol, HistoricalP11Protocol, HistoricalOwnerCycleProtocol, HistoricalAuthorityProtocol, HistoricalSixCountProtocol, b64,
            )
        except ModuleNotFoundError:
            from targetlab.verify_scoped_authority_fair20_report import (
                Protocol, HistoricalPreVPNContinuityProtocol, HistoricalPreTCPConnectProtocol, HistoricalPrePacingProtocol, HistoricalPreContextProtocol, HistoricalPreStartupCheckProtocol, HistoricalPreHandshakeProtocol, HistoricalPreRaceSkipProtocol, HistoricalPreDirectFamilyProtocol, HistoricalPreSelectionDetailProtocol, HistoricalPreMonitorBatchProtocol, HistoricalPreTLSRaceProtocol,
                HistoricalPreLiveSelectorsProtocol, HistoricalPreSelectorOverridesProtocol, HistoricalPreRouteSourceProtocol, HistoricalPreTrustedLANSubscriptionProtocol, HistoricalPreSubscriptionCheckProtocol, HistoricalPreProfileIntroductionProtocol, HistoricalPreAddressLookupProtocol, HistoricalPreDraftMetadataProtocol, HistoricalPreReceiptProtocol, HistoricalP11Protocol, HistoricalOwnerCycleProtocol, HistoricalAuthorityProtocol, HistoricalSixCountProtocol, b64,
            )
        repo = Path(__file__).resolve().parents[1]
        historical = repo / "scripts/targetlab/descriptor_snapshots"
        # The retained original fingerprint selects ONE reviewed exact descriptor.
        # Do not probe decoders or decode old headers with whichever schema is current.
        versions = {
            "sha256:" + reader.SCHEMA_SHA: (reader, descriptor)
            for reader, descriptor in (
                (Protocol, repo / "contracts/netpilot/v1/schema.pb"),
                (HistoricalPreVPNContinuityProtocol, historical / "pre-vpn-continuity-224c.schema.pb"),
                (HistoricalPreTCPConnectProtocol, historical / "pre-tcp-connect-ca80.schema.pb"),
                (HistoricalPrePacingProtocol, historical / "pre-trial-pacing-5d3f.schema.pb"),
                (HistoricalPreContextProtocol, historical / "pre-selection-context-0f26.schema.pb"),
                (HistoricalPreStartupCheckProtocol, historical / "pre-startup-check-08f7.schema.pb"),
                (HistoricalPreHandshakeProtocol, historical / "pre-background-handshake-f83f.schema.pb"),
                (HistoricalPreRaceSkipProtocol, historical / "pre-race-skip-f9c3.schema.pb"),
                (HistoricalPreDirectFamilyProtocol, historical / "pre-direct-family-c938.schema.pb"),
                (HistoricalPreSelectionDetailProtocol, historical / "pre-selection-detail-d71f.schema.pb"),
                (HistoricalPreMonitorBatchProtocol, historical / "pre-monitor-batch-3677.schema.pb"),
                (HistoricalPreTLSRaceProtocol, historical / "pre-tls-race-a7de.schema.pb"),
                (HistoricalPreLiveSelectorsProtocol, historical / "pre-live-selectors-25f7.schema.pb"),
                (HistoricalPreSelectorOverridesProtocol, historical / "pre-selector-overrides-fa17.schema.pb"),
                (HistoricalPreRouteSourceProtocol, historical / "pre-route-source-574d.schema.pb"),
                (HistoricalPreTrustedLANSubscriptionProtocol, historical / "pre-trusted-lan-subscription-75b9.schema.pb"),
                (HistoricalPreSubscriptionCheckProtocol, historical / "pre-subscription-check-ed03.schema.pb"),
                (HistoricalPreProfileIntroductionProtocol, historical / "pre-profile-introduction-66d6.schema.pb"),
                (HistoricalPreAddressLookupProtocol, historical / "pre-address-lookup-5adc.schema.pb"),
                (HistoricalPreDraftMetadataProtocol, historical / "pre-draft-metadata-acec.schema.pb"),
                (HistoricalPreReceiptProtocol, historical / "pre-receipt-8c15.schema.pb"),
                (HistoricalP11Protocol, historical / "p11-3080.schema.pb"),
                (HistoricalOwnerCycleProtocol, historical / "owner-cycle-d4fd.schema.pb"),
                (HistoricalAuthorityProtocol, historical / "authority-ccf9.schema.pb"),
                (HistoricalSixCountProtocol, historical / "six-count-d52e.schema.pb"),
            )
        }
        fingerprint = checkpoint.get("schema_fingerprint")
        _owned_need(isinstance(fingerprint, str) and fingerprint in versions, "owner-cycle explicit original schema version required")
        reader, descriptor = versions[fingerprint]
        protocol = reader(descriptor.read_bytes())
        _owned_need(protocol.fingerprint == fingerprint, "owner-cycle original descriptor differs")
        run = checkpoint.get("run_id", "")
        prefix = "scoped-identity" if identity else "scoped-public-owner-cycle"
        _owned_need(isinstance(run, str) and re.fullmatch(r"[0-9a-f]{16}", run) and
                    checkpoint.get("fixture_source_name") == f"{prefix}-{run}.yaml",
                    "owner-cycle exact original run/source name differs")
        decode = lambda name, value: protocol.decode(name, b64(value, 64 * 1024))
        record = slot["record"]
        if identity:
            review = decode("EnhancementGrantReview", checkpoint["MATCH_review_base64"])
            _owned_need(review["review_sha256"] == record["review_sha256"], "identity original record review differs")
            labels = ("identity_MATCH_fresh_choices", "identity_MATCH_preview", "identity_ONLY_MATCH_confirm")
            slot_key = "MATCH_slot_base64"
        else:
            reviews = [(label, decode("EnhancementGrantReview", checkpoint[label + "_new_review_base64"]))
                       for label in ("N1", "N2") if label + "_new_review_base64" in checkpoint]
            matches = [(label, review) for label, review in reviews if review["review_sha256"] == record["review_sha256"]]
            _owned_need(len(matches) == 1, "owner-cycle unique original record review required")
            label, review = matches[0]
            choices = decode("ReadEnhancementGrantChoicesResponse", checkpoint[label + "_choices_base64"])
            labels = (label + "_fresh_choices", label + "_new_review", label + "_NEW_explicit_confirm")
            slot_key = label + "_confirmed_slot_base64"
        exchanges = checkpoint["exchanges"]
        _owned_need(isinstance(exchanges, list) and len(exchanges) <= 512 and all(isinstance(row, dict) for row in exchanges),
                    "owner-cycle original exchanges bound")
        wires = []; conflicts = []
        for wire_label, operation in zip(labels, ("read_enhancement_grant_choices", "preview_enhancement_grant", "confirm_enhancement_grant")):
            rows = [row for row in exchanges if row.get("label") == wire_label]
            retry_choices = identity and operation == "read_enhancement_grant_choices"
            _owned_need(rows and (retry_choices or len(rows) == 1), "owner-cycle unique original exchange required")
            for index, row in enumerate(rows):
                q = decode("RequestEnvelope", row["request_base64"])
                a = decode("ResponseEnvelope", row["response_base64"])
                _owned_need(q.get("protocol_version") == a.get("protocol_version") == 1 and
                            q.get("schema_fingerprint") == a.get("schema_fingerprint") == fingerprint and
                            q.get("request_id") and q["request_id"] == a.get("request_id") and
                            set(q.get("execute", {})) == {operation} and
                            0 < a["completed_unix_ms"] <= q["deadline_unix_ms"], "owner-cycle original wire custody differs")
                if identity and operation != "confirm_enhancement_grant":
                    _owned_need("mutation_ref" not in q, "identity choices/review must be original reads")
                if "error" in a:
                    _owned_need(retry_choices and index < len(rows) - 1 and "execute" not in a and
                                a["error"].get("code") == 3 and a["error"].get("origin") == 2,
                                "identity only original Core state-conflict reads may precede success")
                    conflicts.append((q, a, q["execute"][operation]))
                    continue
                _owned_need(index == len(rows) - 1 and set(a.get("execute", {})) == {operation},
                            "owner-cycle unique original success required")
                wires.append((q, a, q["execute"][operation], a["execute"][operation]))
        (q157, a157, request, fresh), (q158, a158, preview, previewed), (q159, a159, confirm, confirmed) = wires
        _owned_need(len({q["request_id"] for q, _, _, _ in wires}) == 3 and
                    a157["completed_unix_ms"] <= a158["completed_unix_ms"] <= a159["completed_unix_ms"],
                    "owner-cycle original wire order differs")
        if identity:
            choices = fresh  # This producer retains choices in its original wire, never in SQL/top-level config.
            attempts = conflicts + [(q157, a157, request)]
            ids = [q["request_id"] for q, _, _ in conflicts] + [q["request_id"] for q, _, _, _ in wires]
            versions = [c["expected_state_version"] for _, _, c in attempts]
            _owned_need(len(set(ids)) == len(ids) and
                        [row["label"] for row in exchanges if row.get("label") in labels] ==
                        [labels[0]] * len(attempts) + list(labels[1:]) and
                        all({k: v for k, v in c.items() if k != "expected_state_version"} ==
                            {k: v for k, v in request.items() if k != "expected_state_version"} for _, _, c in attempts) and
                        all(v["lineage"] == side["lineage"] and 0 < v["generation"] <= side["generation"] for v in versions) and
                        [v["generation"] for v in versions] == sorted(v["generation"] for v in versions) and
                        [a["completed_unix_ms"] for _, a, _ in attempts] == sorted(a["completed_unix_ms"] for _, a, _ in attempts) and
                        len({q["deadline_unix_ms"] for q, _, _ in attempts}) == 1 and
                        max(q["deadline_unix_ms"] for q, _, _ in attempts) - min(a["completed_unix_ms"] for _, a, _ in attempts) <= 3000,
                        "identity original bounded choices attempts differ")
            source = decode("RouteAuthoritySource", checkpoint["source_base64"])
            _owned_need("target" not in request and "expected_choices_revision" not in request and
                        source["profile_id"] == slot["profile_id"] and
                        re.fullmatch(r"sha256:[0-9a-f]{64}", source["artifact_sha256"]) and
                        re.fullmatch(r"rm1:[0-9a-f]{32}:[1-9][0-9]{0,18}", source["owner_epoch"]) and
                        source["artifact_sha256"] == request["expected_artifact_sha256"] and
                        source["owner_epoch"] == request["expected_owner_epoch"], "identity original runtime source differs")
        configuration = choices["configuration_revision"]
        _owned_need(re.fullmatch(r"sha256:[0-9a-f]{64}", configuration) and
                    configuration == fresh["configuration_revision"] == review["configuration_revision"] ==
                    request["expected_configuration_revision"] == preview["expected_configuration_revision"] and
                    checkpoint.get("fixture_configuration_revision", configuration) == configuration,
                    "owner-cycle independent configuration differs")
        _owned_need(choices["profile_id"] == fresh["profile_id"] == review["profile_id"] ==
                    request["profile_id"] == preview["profile_id"] == slot["profile_id"] and
                    {k: v for k, v in choices.items() if k != "source_state_version"} ==
                    {k: v for k, v in fresh.items() if k != "source_state_version"} and
                    choices["kind"] == request["kind"] == 2 and request.get("offset", 0) == 0 and request["limit"] == 32 and
                    0 < choices["total_choices"] == choices["next_offset"] == len(choices["rules"]) <= 128 and
                    preview["catalog_identity_sha256"] == choices["catalog_identity_sha256"] and
                    preview["expected_state_version"] == fresh["source_state_version"] and previewed["review"] == review,
                    "owner-cycle original choices/review source differs")
        versions = [choices["source_state_version"], request["expected_state_version"], fresh["source_state_version"]]
        _owned_need(all(v["lineage"] == side["lineage"] and 0 < v["generation"] <= side["generation"] for v in versions) and
                    max(v["generation"] for v in versions[:2]) <= versions[2]["generation"], "owner-cycle source lineage differs")
        permissions = {"within_original_group": False, "direct_to_proxy": False, "proxy_to_direct": True,
                       "active_probe": False, "hedge": False}
        _owned_need(review["permissions"] == preview["permissions"] == permissions and set(review["scope"]) == {"rule"},
                    "owner-cycle explicit original permissions differ")
        rule = review["scope"]["rule"]
        selected = [r for r in choices["rules"] if r["rule_fingerprint"] == rule["rule_fingerprint"]]
        _owned_need(len(selected) == 1 and selected[0].get("descriptor_known") is True and
                    not selected[0].get("disabled", False) and not selected[0].get("adapter_is_group", False) and
                    rule["original_adapter_type"] == "node" and
                    all(selected[0].get(k, 0 if k == "binding_ordinal" else "") == rule.get(k, 0 if k == "binding_ordinal" else "")
                        for k in ("binding_ordinal", "rule_space", "rule_fingerprint", "kind", "value", "original_adapter")) and
                    preview["rule"] == {"binding_ordinal": rule.get("binding_ordinal", 0)}, "owner-cycle original rule differs")
        if identity:
            _owned_need(len(choices["rules"]) == 1 and rule["kind"].upper() == "MATCH" and
                        rule["original_adapter"] == f"OwnedIdentitySocks-{run}" and
                        decode("EnhancementGrantRuleChoice", checkpoint["MATCH_rule_base64"]) == selected[0],
                        "identity original complete MATCH rule differs")
        model = json.loads(json.dumps(record))
        model["record_id"] = model.pop("id")
        _owned_need(model["scope"].pop("kind") == "rule", "owner-cycle exact rule record required")
        _owned_need(protocol.canonical_mutation("EnhancementGrantScope", model["scope"]) ==
                    protocol.canonical_mutation("EnhancementGrantScope", review["scope"]) and
                    protocol.canonical_mutation("EnhancementGrantPermissions", model["permissions"]) == permissions and
                    review["scope_sha256"] == slot["scope_sha256"], "owner-cycle complete reviewed record differs")
        expected_confirm = {"profile_id": review["profile_id"], "review_id": review["review_id"], "review_sha256": review["review_sha256"],
                            "expected_collection_revision": review["collection_revision"], "expected_slot_revision": review["slot_revision"]}
        receipt, result = confirmed["mutation"], confirmed["result"]
        _owned_need(confirm == expected_confirm and receipt["state"] == 3 and receipt["ref"] == q159["mutation_ref"] and
                    receipt["ref"]["operation"] == protocol.operation_number("confirm_enhancement_grant") and
                    receipt["ref"]["created_unix_ms"] <= receipt["terminal_unix_ms"] <= review["valid_until_unix_ms"] and
                    result["profile_id"] == slot["profile_id"] and result["record_id"] == record["id"] and
                    result["record_sha256"] == record["identity_sha256"] and result["revision"] == record["revision"] and
                    result["desired_state"] == "active", "owner-cycle original Confirm differs")
        if identity:
            _owned_need(slot_key in checkpoint and receipt["terminal_unix_ms"] <= a159["completed_unix_ms"],
                        "identity original complete slot/Confirm completion required")
        mode = "original_review_and_COMMITTED_record_digest_without_slot_capture"
        if slot_key in checkpoint:
            active = decode("EnhancementGrantSlot", checkpoint[slot_key])
            _owned_need(protocol.canonical_mutation("EnhancementGrantRecord", active["record"]) ==
                        protocol.canonical_mutation("EnhancementGrantRecord", model) and
                        active["profile_id"] == slot["profile_id"] and active["scope_sha256"] == slot["scope_sha256"] and
                        active["revision"] == record["revision"] and active["desired_state"] == "active" and
                        active["reason"] == "explicit_review_confirm" and active["changed_at_unix_ms"] == record["created_at_unix_ms"] and
                        active["slot_revision"] == result["slot_revision"], "owner-cycle captured slot differs")
            mode = ("original_identity_MATCH_review_slot_and_COMMITTED_record_digest" if identity else
                    "original_typed_confirmed_slot_and_COMMITTED_record_digest")
        return {"configuration_revision": configuration, "confirm_payload": confirm, "receipt": receipt, "mode": mode}
    except (KeyError, TypeError, ValueError, IndexError, OSError):
        raise RetentionError("owned terminal capacity: owner-cycle typed evidence malformed or incomplete") from None


def _owned_origin(side: dict[str, Any], checkpoint: dict[str, Any], slot: dict[str, Any]) -> dict[str, Any]:
    purposes = {"production_explicit_RULE_review_confirm_revoke_and_user_restoration",
                "distinct_specific_DOMAIN_DIRECT_and_real_MATCH_healthy_proxy",
                "explicit_RULE_public_cold_warm_functional_and_same_exit_denial",
                "actual_trusted_domains_same_MATCH_single_grant",
                "same_grant_original_target_sample_natural_expiry_with_independent_current_source"}
    record = slot["record"]; profile = slot["profile_id"]
    identity = checkpoint.get("purpose") == "actual_same_MATCH_learning_key_identity_isolation"
    cycle = (_owned_cycle_source(side, checkpoint, slot) if checkpoint.get("purpose") ==
             "owned_runtime_owner_generation_retirement_and_explicit_new_review_recovery" else
             _owned_cycle_source(side, checkpoint, slot, identity=True) if identity else None)
    configuration = cycle["configuration_revision"] if cycle is not None else checkpoint.get("fixture_configuration_revision")
    _owned_need((checkpoint.get("purpose") in purposes or cycle is not None) and re.fullmatch(r"[0-9a-f]{16}", checkpoint.get("run_id", "")) and
                isinstance(checkpoint.get("original_profiles"), dict) and profile not in checkpoint["original_profiles"] and
                checkpoint.get("fixture_profile_id") == profile == record["source"]["profile_id"] and
                checkpoint.get("fixture_content_sha256") == record["source"]["content_sha256"] and
                configuration == record["source"]["configuration_revision"], "exact original owned checkpoint required")
    _owned_need(slot["state"] == "revoked" and slot.get("reason") == "explicit_revoke" and
                record.get("origin") == "explicit_review_confirm", "only explicitly revoked owned terminals qualify")
    clone = {**record, "identity_sha256": ""}
    canonical = json.dumps({"domain": "netpilot-enhancement-record-v1", "record": clone}, ensure_ascii=False, separators=(",", ":"))
    for source, escaped in (("&", "\\u0026"), ("<", "\\u003c"), (">", "\\u003e"), ("\u2028", "\\u2028"), ("\u2029", "\\u2029")):
        canonical = canonical.replace(source, escaped)
    _owned_need(record["identity_sha256"] == "sha256:" + hashlib.sha256(canonical.encode()).hexdigest(), "complete record identity differs")
    matches = {name: [] for name in ("save_profile", "confirm_enhancement_grant", "revoke_enhancement_grant", "delete_profile")}
    for row in side["journal"]:
        op = row["operation"]
        if op not in matches or row["state"] != "committed": continue
        payload = row["payload"]; result = row["result"]
        q = json.loads(payload); v = json.loads(result)
        selected = (v.get("profile_id") == profile if op in ("save_profile", "delete_profile") else
                    q.get("profile_id") == profile and v.get("record_id") == record["id"])
        if not selected: continue
        payload = payload.encode() if isinstance(payload, str) else payload
        result = result.encode() if isinstance(result, str) else result
        logical = row["logical_id"].split(":")
        _owned_need(len(logical) == 4 and logical[0] == "m1" and
                    logical[1:3] == [str(row["created_unix_ms"]), str(row["expires_unix_ms"])] and
                    re.fullmatch(r"[0-9a-f]{32}", logical[3]) and
                    hashlib.sha256(payload).hexdigest() == row["payload_sha256"] and
                    row["fingerprint"] == "sha256:" + row["payload_sha256"] and
                    hashlib.sha256(result).hexdigest() == row["result_sha256"] and
                    row["reservation_lineage"] == row["terminal_lineage"] == side["lineage"] and
                    0 < row["reservation_generation"] < row["terminal_generation"] <= side["generation"] and
                    0 < row["created_unix_ms"] <= row["completed_unix_ms"] <= row["expires_unix_ms"] and
                    not row["error_code"] and not row["error_message"], "original COMMITTED journal custody differs")
        matches[op].append((row, q, v))
    _owned_need(all(len(rows) == 1 for rows in matches.values()), "unique original create/confirm/revoke/delete COMMITTED chain required")
    save, confirm, revoke, delete = (matches[name][0] for name in matches)
    _owned_need("profile_id" not in save[1] and "owner" not in save[1] and
                save[1].get("source_name") == checkpoint.get("fixture_source_name") and
                save[1].get("content_descriptor", {}).get("content_sha256") == record["source"]["content_sha256"] and
                confirm[1].get("review_sha256") == record["review_sha256"] and
                confirm[2].get("record_sha256") == revoke[2].get("record_sha256") == record["identity_sha256"] and
                confirm[2].get("revision") == record["revision"] and confirm[2].get("state") == "active" and
                revoke[1].get("record_id") == record["id"] and revoke[1].get("expected_record_revision") == record["revision"] and
                revoke[1].get("expected_record_sha256") == record["identity_sha256"] and
                revoke[2].get("revision") == slot["revision"] and revoke[2].get("state") == "revoked" and
                delete[1].get("profile_id") == profile and
                delete[1].get("owner", {}).get("summary", {}).get("id") == profile and
                delete[1]["owner"]["summary"].get("source_name") == checkpoint["fixture_source_name"] and
                delete[1]["owner"]["summary"].get("content_sha256") == record["source"]["content_sha256"] and
                save[0]["terminal_generation"] < confirm[0]["terminal_generation"] < revoke[0]["terminal_generation"] < delete[0]["terminal_generation"] and
                record["created_at_unix_ms"] <= slot["changed_at_unix_ms"] <= revoke[0]["completed_unix_ms"], "original owned creation/consent/revoke/delete identity differs")
    if cycle is not None:
        receipt = cycle["receipt"]; row = confirm[0]; ref = receipt["ref"]
        _owned_need(cycle["confirm_payload"] == confirm[1] and ref["logical_id"] == row["logical_id"] and
                    ref["payload_fingerprint"] == row["fingerprint"] and ref["created_unix_ms"] == row["created_unix_ms"] and
                    ref["expires_unix_ms"] == row["expires_unix_ms"] and
                    receipt["state_version"] == {"lineage": row["terminal_lineage"], "generation": row["terminal_generation"]} and
                    receipt["terminal_unix_ms"] == row["completed_unix_ms"], "owner-cycle original Confirm journal differs")
    return {"confirm": confirm[0], "revoke": revoke[0], "revoke_result": revoke[2], "delete": delete[0],
            **({"identity_mode" if identity else "owner_cycle_mode": cycle["mode"]} if cycle is not None else {})}


def _owned_terminal_capacity(before: dict[str, Any], after: dict[str, Any], proof_ref: dict[str, Any]) -> dict[str, Any]:
    try:
        proof = json.loads(_owned_ref(proof_ref))
        _owned_need(set(proof) == {"before_tar", "after_tar", "new_checkpoint", "old_origins"}, "exact proof inputs required")
        _owned_need(before["evidence_version"] == after["evidence_version"] == EVIDENCE_VERSION, "fresh v4 evidence required")
        b = _owned_snapshot(proof["before_tar"], before); a = _owned_snapshot(proof["after_tar"], after)
        _owned_need(re.fullmatch(r"s1:[0-9a-f]{32}", b["lineage"]) and b["lineage"] == a["lineage"], "same canonical Core lineage required")
        _owned_need(configuration_projection(b["business"]) == configuration_projection(a["business"]) and
                    all(b["business"].get(name) == a["business"].get(name) for name in
                        ("runtime_persistent_repairs", "runtime_temporary_target_routes")), "another configuration or authority changed")
        # This explicit exception never relies on time-sensitive Core/Host GC allowances.
        retain_hashes(before["core_history"], after["core_history"])
        retain_hashes(before["host_history"], after["host_history"])
        users = set(b["business"]["profiles"])
        checkpoint = json.loads(_owned_ref(proof["new_checkpoint"]))
        _owned_need(users == set(a["business"]["profiles"]) == set(checkpoint["original_profiles"]), "original user profile set differs")
        bg, ag = b["business"]["enhancement_grants"], a["business"]["enhancement_grants"]
        key = lambda row: digest([row["profile_id"], row["scope_sha256"]])
        bm = {key(row): row for row in bg["slots"]}; am = {key(row): row for row in ag["slots"]}
        _owned_need(len(bm) == len(bg["slots"]) and len(am) == len(ag["slots"]), "unique slot identities required")
        missing, added = set(bm) - set(am), set(am) - set(bm)
        origins = proof["old_origins"]
        _owned_need(0 < len(missing) == len(added) == len(origins) <= 64 and
                    missing == {row["slot_identity"] for row in origins}, "exact bounded missing/new membership required")
        _owned_need(all(bm[k] == am[k] and b["raw"][k] == a["raw"][k] for k in bm.keys() & am.keys()), "another original slot changed")
        for old in origins:
            k = old["slot_identity"]; slot = bm[k]
            _owned_need(slot["profile_id"] not in users and hashlib.sha256(b["raw"][k]).hexdigest() == old["raw_slot_sha256"], "user or unpinned old slot cannot qualify")
            _owned_origin(b, json.loads(_owned_ref(old["checkpoint"])), slot)
        new = []
        for k in added:
            slot = am[k]
            _owned_need(slot["profile_id"] not in users and slot["profile_id"] not in b["business"]["profiles"], "new terminal is user authority")
            origin = _owned_origin(a, checkpoint, slot)
            _owned_need(origin["confirm"]["terminal_generation"] > b["generation"] and
                        slot["revision"] > bg["epoch"] and slot["record"]["created_at_unix_ms"] >= bg["clock_unix_ms"] and
                        origin["revoke_result"]["epoch"] == slot["revision"] + 1, "new original revoke/prune epoch differs")
            new.append((slot, origin))
        terminal = lambda row: row["state"] in ("revoked", "expired")
        _owned_need(sum(terminal(row) for row in bm.values()) == 128, "original terminal capacity must be exactly128")
        ordered = sorted(bg["slots"] + sorted((row for row, _ in new), key=lambda row: row["revision"]), key=lambda row: row["revision"], reverse=True)
        kept = []; count = 0
        for row in ordered:
            if terminal(row):
                count += 1
                if count > 128: continue
            kept.append(row)
        raw = {**b["raw"], **a["raw"]}
        _owned_need(kept == ag["slots"] and b"[" + b",".join(raw[key(row)] for row in kept) + b"]" == a["array"], "actual SQL rows are not the exact production keep128 result")
        deleted = {origin["delete"]["logical_id"] for _, origin in new}
        _owned_need(bg["schema_version"] == ag["schema_version"] and bg["migration"] == ag["migration"] and
                    a["generation"] == max(origin["delete"]["terminal_generation"] for _, origin in new) and
                    ag["epoch"] == max(origin["revoke_result"]["epoch"] for _, origin in new) + len(deleted) and
                    ag["clock_unix_ms"] == max(bg["clock_unix_ms"], *(row["changed_at_unix_ms"] for row, _ in new)), "final original generation/epoch/clock differs")
        return {"proof_sha256": proof_ref["sha256"], "covered_missing_identities": sorted(missing),
                "new_terminal_identities": sorted(added), "exact_original_owned_terminal_keep128_verified": True}
    except RetentionError:
        raise
    except (KeyError, TypeError, ValueError, IndexError, OSError, sqlite3.Error, tarfile.TarError):
        raise RetentionError("owned terminal capacity: malformed or incomplete original proof") from None


def verify_retention(before: dict[str, Any], after: dict[str, Any], apk_sha256: str) -> None:
    _verify_retention(before, after, apk_sha256, runtime=False)


def verify_runtime_retention(before: dict[str, Any], after: dict[str, Any], apk_sha256: str, *,
                             owned_terminal_capacity_proof: dict[str, Any] | None = None) -> dict[str, Any] | None:
    """Default strict v4; optional SHA-pinned original owned-fixture proof is host-only.

    No CLI mode is weakened. The caller collects original snapshots once and may
    pass their exact archives/checkpoints to this pure verifier without device replay.
    A returned proof receipt is a new criterion, never a rewrite of an old strict FAIL.
    """
    return _verify_retention(before, after, apk_sha256, runtime=True,
                             owned_terminal_capacity_proof=owned_terminal_capacity_proof)


def _verify_retention(before: dict[str, Any], after: dict[str, Any], apk_sha256: str, *, runtime: bool,
                      owned_terminal_capacity_proof: dict[str, Any] | None = None) -> dict[str, Any] | None:
    if before.get("evidence_version") not in (2, 3, EVIDENCE_VERSION) or after.get("evidence_version") not in (2, 3, EVIDENCE_VERSION):
        raise RetentionError("fresh extended old-APK baseline is required")
    if before["evidence_version"] == EVIDENCE_VERSION and after["evidence_version"] != EVIDENCE_VERSION:
        raise RetentionError("witness-aware evidence cannot downgrade to omit protected witnesses")
    if before["evidence_version"] >= 3 and after["evidence_version"] < 3:
        raise RetentionError("Host witness-aware evidence cannot downgrade")
    # v2 never gains Host exceptions; only two fresh v4 captures gain Core exceptions.
    witness_aware = before["evidence_version"] >= 3 and after["evidence_version"] >= 3
    core_witness_aware = before["evidence_version"] == after["evidence_version"] == EVIDENCE_VERSION
    if core_witness_aware and any("core_gc" not in item for item in (before, after)):
        raise RetentionError("fresh Core witness-aware retained-data evidence is required")
    if witness_aware and any("host_gc" not in item for item in (before, after)):
        raise RetentionError("fresh witness-aware retained-data evidence is required")
    for snapshot in (before, after):
        if any(key not in snapshot for key in ("installed_apk_sha256", "core_schema", "captured_unix_ms")) or (
                snapshot.get("profile_bodies_verified") is not True):
            raise RetentionError("extended retained-data evidence is incomplete")
    if after["installed_apk_sha256"] != apk_sha256:
        raise RetentionError("installed APK differs from the requested upgrade artifact")
    if runtime and before["installed_apk_sha256"] != apk_sha256:
        raise RetentionError("runtime retention requires the same requested APK before and after")
    if runtime and before["core_schema"] != after["core_schema"]:
        raise RetentionError("runtime retention requires an unchanged Core schema")
    if not runtime and before["installed_apk_sha256"] == apk_sha256:
        raise RetentionError("an unchanged APK does not prove an upgrade")
    for key in ("serial", "lineage_sha256", "preferences_sha256", "host_lineage_sha256",
                "routing_policy_handoff_sha256", "private_documents"):
        if key not in before or key not in after or before[key] != after[key]:
            raise RetentionError(f"upgrade did not retain {key}")
    if before["core_schema"] > after["core_schema"]:
        raise RetentionError("schema downgrade is not an upgrade proof")
    # Subset comparison accepts new initialization rows, never loss of old data.
    for key in ("protected_configuration", "core_identity", "core_history", "host_history"):
        if key not in before or key not in after:
            raise RetentionError("extended retained-data evidence is incomplete")
        if key == "core_history" and core_witness_aware:
            try:
                core_covered = allowed_core_gc(before, after)
            except (CoreGCError, KeyError, TypeError, ValueError):
                raise RetentionError("Core GC witness does not prove exact original terminal receipt retention") from None
            for table, original in before[key].items():
                if table != "core_mutation_journal":
                    retain_hashes(original, after[key][table])
                    continue
                kept = {**original, "rows": {}}
                for identity, row in original["rows"].items():
                    receipts = {k:v for k,v in row["receipt"].items() if k not in core_covered.get(identity, set())}
                    if identity not in after[key][table]["rows"] and row["receipt"] and not receipts:
                        continue
                    kept["rows"][identity] = {**row, "receipt": receipts}
                retain_hashes(kept, after[key][table])
        elif key != "host_history" or not witness_aware:
            retain_hashes(before[key], after[key])
    if after["captured_unix_ms"] < before["captured_unix_ms"]:
        raise RetentionError("capture clock regressed")
    for key in ("profile_count", "rule_count"):
        if key not in before or key not in after or after[key] < before[key]:
            raise RetentionError("retained configuration cardinality regressed")
    if "metadata_counters" not in before or "metadata_counters" not in after:
        raise RetentionError("retained metadata evidence is incomplete")
    retain_counters(before["metadata_counters"], after["metadata_counters"])
    if witness_aware:
        try:
            covered = allowed_gc(before, after)
        except (WitnessError, KeyError, TypeError, ValueError):
            raise RetentionError("Host GC witness does not prove exact original bundle retention") from None
        # Only precisely covered missing identities are removed from the
        # comparison. Every field of every remaining row keeps the v2 rules.
        for table, original in before["host_history"].items():
            if table not in after["host_history"]:
                raise RetentionError("a protected Host history table disappeared")
            kept = {**original, "rows": {key: row for key, row in original["rows"].items()
                                      if key not in covered.get(table, set())}}
            retain_hashes(kept, after["host_history"][table])
    if "protected_authority" not in before or "protected_authority" not in after:
        raise RetentionError("retained authority evidence is incomplete")
    owned = _owned_terminal_capacity(before, after, owned_terminal_capacity_proof) if owned_terminal_capacity_proof is not None else None
    for kind in ("grant", "persistent", "temporary"):
        if kind not in before["protected_authority"] or kind not in after["protected_authority"]:
            raise RetentionError("retained authority evidence is incomplete")
        original = before["protected_authority"][kind]
        if kind == "grant" and owned is not None:
            original = {**original, "rows": {key: row for key, row in original["rows"].items()
                                             if key not in owned["covered_missing_identities"]}}
        retain_authority(original, after["protected_authority"][kind], kind, after["captured_unix_ms"])
    return owned


def retain_hashes(before: Any, after: Any) -> None:
    if isinstance(before, dict):
        if not isinstance(after, dict) or not before.keys() <= after.keys():
            raise RetentionError("a protected identity or field disappeared")
        for key, value in before.items():
            # Historical absent tables may be created by a legitimate migration.
            if key == "present" and value is False:
                continue
            if key == "counters" and isinstance(value, dict):
                retain_counters(value, after[key])
                continue
            retain_hashes(value, after[key])
    elif before != after:
        raise RetentionError("protected immutable contents changed")


def retain_counters(before: dict[str, Any], after: dict[str, Any]) -> None:
    for key, value in before.items():
        if key not in after:
            raise RetentionError("a retained metadata counter disappeared")
        if isinstance(value, dict):
            retain_counters(value, after[key])
        elif not isinstance(after[key], int) or after[key] < value:
            raise RetentionError("a retained metadata counter regressed")


def retain_authority(before: dict[str, Any], after: dict[str, Any], kind: str, now: int) -> None:
    if before["present"] and not after["present"]:
        raise RetentionError("a retained authority collection disappeared")
    if not before["present"]:
        # Schema materialization may add inert migration metadata, not consent.
        if after["rows"] or (kind == "grant" and after["present"] and not after.get("legacy_pending_only")):
            raise RetentionError("schema initialization manufactured an authority record")
        return
    for counter in ("schema_version", "epoch", "clock_unix_ms"):
        if counter not in after or after[counter] < before[counter]:
            raise RetentionError("retained authority metadata regressed")
    retain_hashes(before["migration"], after["migration"])
    for key, row in before["rows"].items():
        current = after["rows"].get(key)
        if current is None:
            raise RetentionError("a retained authority identity disappeared")
        retain_hashes(row["immutable"], current["immutable"])
        retain_hashes(row["uses"], current["uses"])
        if current["scoped"] != row["scoped"] or current["expires_at_unix_ms"] != row["expires_at_unix_ms"]:
            raise RetentionError("retained authority provenance changed")
        if row["state"] == current["state"]:
            for field in ("revision", "changed_at_unix_ms", "reason_sha256"):
                if current[field] != row[field]:
                    raise RetentionError("retained authority transition metadata changed without a transition")
            continue
        legacy_review = (kind == "persistent" and not row["scoped"] and
                         row["state"] in {"enabled", "disabled"} and current["state"] == "needs_review")
        expired = (kind == "temporary" and row["state"] == "active" and current["state"] == "expired" and
                   0 < row["expires_at_unix_ms"] <= current["changed_at_unix_ms"] <= now)
        grant_review = (kind == "grant" and row["state"] == "active" and current["state"] == "needs_review" and
                        current["reason_sha256"] == digest("recovered_lineage_requires_review"))
        if not (legacy_review or expired or grant_review) or current["revision"] <= row["revision"] or (
                current["changed_at_unix_ms"] < row["changed_at_unix_ms"] or current["revision"] > after["epoch"] or
                current["changed_at_unix_ms"] > after["clock_unix_ms"] or current["changed_at_unix_ms"] > now):
            raise RetentionError("upgrade made an unsupported authority transition")


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("mode", choices=("capture", "verify", "verify-runtime"))
    parser.add_argument("--serial", required=True)
    parser.add_argument("--adb", default="adb")
    parser.add_argument("--out", type=Path, required=True)
    parser.add_argument("--before", type=Path)
    parser.add_argument("--apk", type=Path)
    parser.add_argument("--private-archive-out", type=Path,
                        help="optional fresh private0600 tar; existing parent required; retained even when verification fails")
    args = parser.parse_args()
    if not re.fullmatch(r"[A-Za-z0-9._:-]{1,128}", args.serial):
        parser.error("invalid serial")
    if args.mode in ("verify", "verify-runtime") and (args.before is None or args.apk is None):
        parser.error(f"{args.mode} requires --before and --apk")
    output_destination = None
    try:
        paths = [args.out, args.private_archive_out, args.before, args.apk]
        resolved = [path.resolve() for path in paths if path is not None]
        if len(set(resolved)) != len(resolved):
            raise RetentionError("retention input/output destinations must be distinct")
        output_destination = fresh_destination(args.out, create_parents=True)
        evidence = capture(args.adb, args.serial, args.private_archive_out) if args.private_archive_out is not None else capture(args.adb, args.serial)
        if args.private_archive_out is not None:
            print(f"private_archive_sha256={evidence['private_archive']['sha256']}")
            print(f"private_archive_size_bytes={evidence['private_archive']['size_bytes']}")
        if args.mode in ("verify", "verify-runtime"):
            before = json.loads(args.before.read_text())
            apk_sha256 = hashlib.sha256(args.apk.read_bytes()).hexdigest()
            if args.mode == "verify-runtime":
                verify_runtime_retention(before, evidence, apk_sha256)
                evidence["retained_runtime"] = "passed"
            else:
                verify_retention(before, evidence, apk_sha256)
                evidence["retained_upgrade"] = "passed"
        else:
            evidence["retained_upgrade"] = "baseline_only"
        fd = os.open(output_destination[1], os.O_WRONLY | os.O_CREAT | os.O_EXCL | os.O_NOFOLLOW, 0o600, dir_fd=output_destination[0])
        with os.fdopen(fd, "w") as output:
            os.fchmod(output.fileno(), 0o600)
            json.dump(evidence, output, indent=2)
            output.write("\n")
        if args.mode == "verify-runtime":
            print(f"retained_runtime={evidence['retained_runtime']}")
        else:
            print(f"android_upgrade_retention={evidence['retained_upgrade']}")
        print(f"profile_count={evidence['profile_count']}")
        return 0
    except (RetentionError, OSError, ValueError, KeyError, TypeError, sqlite3.Error, subprocess.TimeoutExpired, tarfile.TarError) as error:
        # Never expose snapshot contents through generic parser/database errors.
        detail = str(error) if isinstance(error, RetentionError) else type(error).__name__
        label = "retained_runtime" if args.mode == "verify-runtime" else "android_upgrade_retention"
        print(f"{label}=failed: {detail}")
        return 2
    finally:
        if output_destination is not None:
            os.close(output_destination[0])


if __name__ == "__main__":
    raise SystemExit(main())
