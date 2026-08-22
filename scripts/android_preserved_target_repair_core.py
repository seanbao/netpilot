"""Exact fixed-call/UI/retained-exchange to raw SQLite Core admission census."""
from __future__ import annotations
import base64
import hashlib
import json
from pathlib import Path
import sqlite3

from scripts.targetlab.verify_scoped_authority_fair20_report import go_json


class CoreCensusError(ValueError):
    pass


def need(value, label):
    if not value:
        raise CoreCensusError(label)


def blob(value):
    need(isinstance(value, (bytes, str)), "original_Core_bytes_required")
    return value if isinstance(value, bytes) else value.encode()


def json_object(raw):
    def pairs(items):
        out = {}
        for key, value in items:
            need(key not in out, "duplicate_Core_JSON_field")
            out[key] = value
        return out
    value = json.loads(blob(raw), object_pairs_hook=pairs, parse_constant=lambda _: (_ for _ in ()).throw(CoreCensusError("nonfinite_Core_JSON")))
    need(isinstance(value, dict), "Core_JSON_object_required")
    return value


def rows(root, table):
    path = Path(root)/"no_backup/netpilot/netpilot-runtime-history.sqlite3"
    with sqlite3.connect(path.as_uri()+"?mode=ro", uri=True) as db:
        if not db.execute("SELECT 1 FROM sqlite_master WHERE type='table' AND name=?", (table,)).fetchone():
            return []
        db.row_factory = sqlite3.Row
        value = [dict(row) for row in db.execute('SELECT * FROM "'+table+'" LIMIT 100001')]
    need(len(value) <= 100000, "Core_journal_bound")
    return value


def canonical(protocol, operation, command):
    definition = next(row for row in protocol.messages["netpilot.v1.ExecuteRequest"].values() if row["name"] == operation)
    return go_json(protocol.canonical_mutation(definition["target"], command), sort=True)


def decoded(protocol, type_name, raw):
    need(isinstance(raw, bytes) and 0 < len(raw) <= 2*1024*1024, "bounded_original_typed_Core_value")
    return protocol.decode(type_name, raw)


def validate_core_census(*, protocol, before_root, after_root, manifest, read_file,
                         profile_id, yaml_bytes, typed_intents, retained_exchanges):
    """No producer command allowlist is accepted: identities originate in fixed
    call outcomes, independent original UI intents, or actual retained sends.
    Every after-only journal ID must match that independently derived set.
    """
    original = rows(before_root, "core_mutation_journal")+rows(before_root, "core_mutation_journal_history")
    after_rows = [dict(row, _source_table="current") for row in rows(after_root, "core_mutation_journal")]
    after_rows += [dict(row, _source_table="history") for row in rows(after_root, "core_mutation_journal_history")]
    old_ids = {row["logical_id"] for row in original}
    new = {}
    for row in after_rows:
        if row["logical_id"] not in old_ids:
            new.setdefault(row["logical_id"], []).append(row)
    known = {}

    def witness(operation, command, ref, receipt=None, origin=None):
        need(isinstance(ref, dict) and set(ref) == {"logical_id", "operation", "payload_fingerprint", "created_unix_ms", "expires_unix_ms"}, "complete_original_Core_ref_required")
        need(ref["operation"] == protocol.operation_number(operation) and command.get("profile_id", profile_id) == profile_id,
             "Core_operation_or_profile_foreign")
        raw = canonical(protocol, operation, command)
        need(ref["payload_fingerprint"] == "sha256:"+hashlib.sha256(raw).hexdigest(), "original_Core_canonical_fingerprint_differs")
        value = {"operation": operation, "command": command, "ref": ref, "canonical": raw, "receipts": [], "origins": []}
        prior = known.setdefault(ref["logical_id"], value)
        need(all(prior[key] == value[key] for key in ("operation", "command", "ref", "canonical")), "one_Core_ref_has_different_original_commands")
        if receipt is not None:
            need(receipt.get("ref") == ref and receipt.get("state") == 3 and receipt.get("state_version") and
                 0 < receipt.get("terminal_unix_ms", 0) <= ref["expires_unix_ms"], "original_Core_committed_receipt_required")
            prior["receipts"].append(receipt)
        prior["origins"].append(origin)

    fixed = manifest.get("fixedCoreCalls")
    need(isinstance(fixed, dict) and set(fixed) == {"fixture_save", "fixture_policy", "fixture_delete"}, "all_three_actual_fixed_Core_roles_required")
    fixture = manifest["ownedFixture"]
    content_sha = "sha256:"+hashlib.sha256(yaml_bytes).hexdigest()
    need(fixture["profileId"] == profile_id and fixture["sourceSha256"] == content_sha and fixture["sourceBytes"] == len(yaml_bytes), "owned_fixture_content_differs")
    fixed_refs = {}
    for role, type_name, operation in (("fixture_save", "SaveProfileResponse", "save_profile"),
                                       ("fixture_policy", "RuntimeMutationResponse", "upsert_runtime_policy"),
                                       ("fixture_delete", "DeleteProfileResponse", "delete_profile")):
        item = fixed[role]
        response = decoded(protocol, type_name, read_file(item["response"], "actual-test-client-typed-response-not-wire-envelope"))
        receipt = decoded(protocol, "MutationReceipt", read_file(item["mutation"], "actual-test-client-typed-mutation-receipt"))
        need(item.get("responseType") == type_name and response.get("profile_id") == profile_id and response.get("mutation") == receipt,
             "fixed_actual_typed_response_identity_differs")
        if role == "fixture_save":
            need(item.get("origin") == "actual-test-client-call-arguments" and item.get("clientMethod") == "saveProfile" and
                 item["sourceName"] == fixture["sourceName"] and read_file(item["yaml"], "actual-test-client-call-argument") == yaml_bytes,
                 "original_fixture_save_arguments_differs")
            command = {"source_name": item["sourceName"], "content_descriptor": {"content_sha256": content_sha, "content_size_bytes": len(yaml_bytes)},
                       "initial_routing_policy": {"built_in": {"ref": {"id": "smart-balanced-v1", "version": 2}, "expected_profile_content_sha256": content_sha}}}
        elif role == "fixture_policy":
            need(item.get("origin") == "actual-test-client-call-arguments" and item.get("clientMethod") == "upsertCustomRoutingPolicy" and
                 item.get("argumentType") == "UpsertCustomRoutingPolicyCommand" and item.get("profileId") == profile_id, "fixed_policy_origin_or_type")
            argument = decoded(protocol, "UpsertCustomRoutingPolicyCommand", read_file(item["argument"], "actual-test-client-call-argument"))
            need(argument.get("expected_profile_content_sha256") == content_sha, "fixed_policy_targets_another_source")
            command = {"profile_id": profile_id, "custom": argument}
        else:
            need(item.get("origin") == "actual-retained-test-client-request" and item.get("requestType") == "RequestEnvelope", "fixed_delete_original_request_required")
            request = decoded(protocol, "RequestEnvelope", read_file(item["request"], "actual-retained-test-client-request-envelope"))
            need(request.get("protocol_version") == 1 and request.get("schema_fingerprint") == protocol.fingerprint and
                 set(request.get("execute", {})) == {operation} and request.get("mutation_ref") == receipt.get("ref"), "fixed_delete_request_and_receipt_differs")
            command = request["execute"][operation]
            owner = command.get("owner", {}); summary = owner.get("summary", {})
            need(owner.get("catalog_active_profile_id") == profile_id and summary.get("id") == profile_id and
                 summary.get("source_name") == fixture["sourceName"] and summary.get("content_sha256") == content_sha and
                 summary.get("content_size_bytes") == len(yaml_bytes), "fixed_delete_has_foreign_catalog_or_source")
        witness(operation, command, receipt["ref"], receipt, role)
        fixed_refs[role] = receipt["ref"]["logical_id"]

    ui_refs = set()
    for intent in typed_intents[1:]:
        fields = [key for key in intent if key.endswith(("_apply", "_revoke"))]
        need(len(fields) == 1, "UI_original_repair_operation_required")
        name = fields[0]; pending = intent[name]
        operation = {"temporary_route_apply": "apply_runtime_temporary_target_route", "temporary_route_revoke": "revoke_runtime_temporary_target_route",
                     "persistent_repair_apply": "apply_runtime_persistent_repair", "persistent_repair_revoke": "revoke_runtime_persistent_repair"}[name]
        witness(operation, pending["command"], pending["mutation_ref"], origin="independent-original-UI-intent-and-SQLite")
        ui_refs.add(pending["mutation_ref"]["logical_id"])

    allowed = {"confirm_enhancement_grant", "revoke_enhancement_grant", "apply_runtime_temporary_target_route", "revoke_runtime_temporary_target_route",
               "apply_runtime_persistent_repair", "revoke_runtime_persistent_repair"}
    need(isinstance(retained_exchanges, dict) and set(retained_exchanges) <= {"exchanges", "scoped_preparation_exchanges"}, "actual_retained_exchange_families_required")
    for family, entries in retained_exchanges.items():
        need(isinstance(entries, list) and len(entries) <= 10000, "retained_exchange_bound")
        for item in entries:
            need(isinstance(item, dict) and set(item) == {"label", "request_base64", "response_base64"}, "complete_actual_exchange_required")
            try:
                q = decoded(protocol, "RequestEnvelope", base64.b64decode(item["request_base64"], validate=True))
                a = decoded(protocol, "ResponseEnvelope", base64.b64decode(item["response_base64"], validate=True))
            except (ValueError, TypeError):
                raise CoreCensusError("actual_exchange_protobuf_invalid") from None
            need(q.get("protocol_version") == a.get("protocol_version") == 1 and q.get("schema_fingerprint") == a.get("schema_fingerprint") == protocol.fingerprint and
                 q.get("request_id") and q["request_id"] == a.get("request_id"), "actual_exchange_metadata_differ")
            if "mutation_ref" not in q:
                continue  # Query selectors never become newly dispatched commands.
            need(len(q.get("execute", {})) == 1, "one_actual_Core_operation_required")
            operation, command = next(iter(q["execute"].items()))
            need(operation in allowed, "unreviewed_retained_mutation_operation")
            if typed_intents and operation not in {"confirm_enhancement_grant", "revoke_enhancement_grant"}:
                need(q["mutation_ref"]["logical_id"] in ui_refs, "observer_substituted_a_UI_repair_mutation")
            # A sent pre-admission error has no new Core identity. Never infer an
            # arbitrary after-row from its label or silently accept an admitted error.
            if "error" in a:
                need(q["mutation_ref"]["logical_id"] not in new, "admitted_error_needs_original_terminal_proof")
                continue
            response = a.get("execute", {}).get(operation)
            need(isinstance(response, dict) and isinstance(response.get("mutation"), dict), "actual_mutation_acknowledgement_missing")
            witness(operation, command, q["mutation_ref"], response["mutation"], "actual-retained-test-exchange:"+family)

    need(set(new) == set(known), "Core_census_has_missing_or_foreign_logical_IDs")
    facts = {}
    for logical, expected in known.items():
        current = [row for row in new[logical] if row["_source_table"] == "current"]
        need(len(current) == 1 and current[0]["state"] == "committed", "original_Core_current_terminal_missing_or_conflicting")
        live = current[0]
        committed = []
        for row in new[logical]:
            ref = expected["ref"]
            need(row["operation"] == expected["operation"] and blob(row["payload"]) == expected["canonical"] and
                 row["payload_sha256"] == hashlib.sha256(expected["canonical"]).hexdigest() and row["fingerprint"] == ref["payload_fingerprint"] and
                 row["created_unix_ms"] == ref["created_unix_ms"] and row["expires_unix_ms"] == ref["expires_unix_ms"], "original_Core_admission_bytes_or_ref_differ")
            if row["_source_table"] == "history":
                need(type(row.get("installed_generation")) is int and type(row.get("superseded_generation")) is int and
                     row["installed_generation"] < row["superseded_generation"] <= live["installed_generation"],
                     "original_Core_history_not_an_older_MVCC_version")
                need(all(row.get(key) == live.get(key) for key in
                         ("dedupe_until_unix_ms", "reservation_lineage", "reservation_generation")),
                     "original_Core_historical_admission_identity_differs")
                if row["state"] == "running":
                    need(all(row.get(key) in (None, 0, "", b"") for key in
                             ("terminal_lineage", "terminal_generation", "completed_unix_ms", "result", "result_sha256", "error_code", "error_message")),
                         "original_Core_nonterminal_history_contains_terminal_outcome")
                else:
                    need(row["state"] == "committed" and all(row.get(key) == live.get(key) for key in
                         ("terminal_lineage", "terminal_generation", "completed_unix_ms", "result", "result_sha256", "error_code", "error_message")),
                         "original_Core_historical_terminal_conflicts_with_current")
            if row["state"] == "committed":
                raw = blob(row["result"])
                need(row["result_sha256"] == hashlib.sha256(raw).hexdigest(), "original_Core_terminal_bytes_differ")
                result = json_object(raw)
                need(result.get("profile_id", profile_id) == profile_id, "Core_terminal_profile_foreign")
                committed.append((row, result))
        need(committed, "original_Core_committed_terminal_missing")
        for receipt in expected["receipts"]:
            need(any(row["terminal_lineage"] == receipt["state_version"]["lineage"] and
                     row["terminal_generation"] == receipt["state_version"]["generation"] and
                     row["completed_unix_ms"] == receipt["terminal_unix_ms"] for row, result in committed), "typed_Core_terminal_not_joined_to_original_SQLite")
        result = next(value for row, value in committed if row["_source_table"] == "current")
        if expected["operation"] in ("save_profile", "upsert_runtime_policy", "delete_profile"):
            need(result.get("profile_id") == profile_id, "fixed_Core_terminal_has_wrong_profile")
        facts[logical] = {key: expected[key] for key in ("operation", "command", "ref", "origins")}
        facts[logical].update(result=result, state_version={"lineage": live["terminal_lineage"], "generation": live["terminal_generation"]})

    config = decoded(protocol, "RuntimeConfigResponse", read_file(fixture["runtimeConfigSnapshot"], "production-typed-runtime-config-read"))
    policy = decoded(protocol, "RoutingPolicyBundle", read_file(fixture["policySnapshot"], "production-typed-policy-read"))
    committed_policy = facts[fixed_refs["fixture_policy"]]["state_version"]
    need(config.get("profile_id") == profile_id and config.get("profile_content_sha256") == content_sha and
         config.get("configuration_revision") and config.get("routing_policy") == policy and
         policy.get("profile_id") == profile_id and policy.get("resolved_profile_content_sha256") == content_sha and
         policy.get("mode") == next(n for n, name in protocol.enums["netpilot.v1.RoutingPolicyMode"].items() if name.endswith("_CUSTOM")) and
         isinstance(policy.get("policy_sha256"), str) and bool(policy["policy_sha256"]) and
         config["state_version"]["lineage"] == committed_policy["lineage"] and
         config["state_version"]["generation"] >= committed_policy["generation"], "runtime_config_not_joined_to_original_fixture_policy")
    return {"Core_census_validated": True, "mutations": facts, "fixed_refs": fixed_refs,
            "runtime_config": config, "fixture_content_sha256": content_sha, "whole_retention_pass": False}
