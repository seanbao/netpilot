#!/usr/bin/env python3
"""Independent read-only joins for the actual Android fair20 report format.

Reuses the frozen contract's bounded descriptor parser and schedule. Serialized
Current fields are observations, never native capabilities. A partial/smoke or
missing physical provenance run always retains formal_proof=false.
"""
from __future__ import annotations

import argparse
import importlib.util
from collections import Counter
from copy import deepcopy
from datetime import datetime
import json
import math
from pathlib import Path
import re
import sys
from urllib.parse import urlsplit

import verify_scoped_authority_fair20_report as V
import android_scoped_authority_fair20 as A
import android_scoped_authority_fair20_remote_peer as Remote

CLASS = "app.netpilot.android.AndroidScopedAuthorityFair20InstrumentedTest"
TEST = "physicalThreeArmColdWarmMatrixUsesExplicitCurrentAuthority"


def verify_instrumentation_argv(provenance, batch, input_sha256):
    enabled = A.validate_selection_diagnostics(batch["mode"], provenance.get("selection_diagnostics", False))
    argv = provenance["instrumentation_argv"]
    expected_tail = ["shell", "am", "instrument", "-w", "-r", "-e", "class", CLASS+"#"+TEST,
        "-e", "netpilotScopedFair20", "true", "-e", "netpilotScopedFair20Run", batch["global_run_id"],
        "-e", "netpilotScopedFair20Mode", batch["mode"], "-e", "netpilotScopedFair20Fixture", f"fair20/{batch['global_run_id']}/batch.json",
        "-e", "netpilotScopedFair20FixtureSha256", input_sha256]
    if enabled:
        expected_tail += ["-e", "netpilotScopedFair20SelectionCapture", "true"]
    expected_tail += ["app.netpilot.android.test/androidx.test.runner.AndroidJUnitRunner"]
    V.need(isinstance(argv, list) and len(argv) > 0 and isinstance(argv[0], str) and argv[0] and
           argv[0:3] == [argv[0], "-s", provenance["device_serial"]] and argv[3:] == expected_tail,
           "actual_exact_instrumentation_argv_selection_diagnostics")
    return enabled


def decode(protocol, name, value):
    return protocol.decode(name, V.b64(value))


def milliseconds(value):
    return int(datetime.fromisoformat(value.replace("Z", "+00:00")).timestamp()*1000)


def wire(record, protocol, seen):
    q = decode(protocol, "RequestEnvelope", record["request_base64"])
    a = decode(protocol, "ResponseEnvelope", record["response_base64"])
    V.need(q.get("protocol_version") == a.get("protocol_version") == 1 and
           q.get("schema_fingerprint") == a.get("schema_fingerprint") == protocol.fingerprint, "wire_exact_current_schema")
    request_id = q.get("request_id")
    V.need(isinstance(request_id, str) and request_id == a.get("request_id") and request_id not in seen, "wire_unique_correlation")
    seen.add(request_id)
    V.need("error" not in a and 0 < a.get("completed_unix_ms", 0) <= q.get("deadline_unix_ms", 0), "wire_success_before_original_deadline")
    if "negotiate" in q:
        V.need("negotiate" in a and "mutation_ref" not in q, "wire_actual_negotiation")
        return "negotiate", q, a, a["negotiate"]
    V.need(len(q.get("execute", {})) == len(a.get("execute", {})) == 1 and set(q["execute"]) == set(a["execute"]), "wire_operation_result_match")
    op = next(iter(q["execute"]))
    result = a["execute"][op]
    if op in ("confirm_enhancement_grant", "revoke_enhancement_grant"):
        V.mutation(q, result, op, protocol)
    elif op.startswith(("read_", "get_", "query_", "preview_")):
        V.need("mutation_ref" not in q, "readonly_no_mutation_identity")
    return op, q, a, result


def grant(arm, protocol, seen):
    exchanges = [(record.get("label"), *wire(record, protocol, seen)) for record in arm["exchanges"]]
    selected = [x for x in exchanges if x[1] in ("read_enhancement_grant_choices", "preview_enhancement_grant", "confirm_enhancement_grant", "revoke_enhancement_grant")]
    if arm["arm"] != "scoped_netpilot":
        V.need(not selected and "grant_slot_base64" not in arm, "baseline_no_grant_or_permission")
        return None, exchanges
    V.need([x[1] for x in selected] == ["read_enhancement_grant_choices", "preview_enhancement_grant", "confirm_enhancement_grant", "revoke_enhancement_grant"] and
           [x[0] for x in selected[:3]] == ["actual157", "actual158", "actual159"], "one_explicit_157_158_159_then_revoke_no_resend")
    _, _, q157, _, choices = selected[0]
    _, _, q158, _, preview = selected[1]
    _, _, q159, _, confirm_result = selected[2]
    _, _, q160, _, revoke_result = selected[3]
    request = q157["execute"]["read_enhancement_grant_choices"]
    review = preview["review"]; slot = decode(protocol, "EnhancementGrantSlot", arm["grant_slot_base64"])
    record = slot["record"]; confirmed = confirm_result["result"]; revoked = revoke_result["result"]
    V.need(choices == decode(protocol, "ReadEnhancementGrantChoicesResponse", arm["choices_base64"]) and
           review == decode(protocol, "EnhancementGrantReview", arm["review_base64"]), "original_157_158_raw_response_join")
    V.need(request["kind"] == choices["kind"] == 2 and request["limit"] == 128 and request.get("offset", 0) == 0 and
           len(choices.get("rules", [])) == choices["next_offset"] == choices["total_choices"] == 1, "single_complete_MATCH_RULE_choices")
    rule = choices["rules"][0]
    V.need(rule["kind"].lower() == "match" and rule["original_adapter"] == "Review" and rule["rule_space"] == "main" and
           rule.get("binding_ordinal", 0) == 0 and rule["descriptor_known"] is True and rule["adapter_is_group"] is True and not rule.get("disabled", False), "actual_single_original_MATCH_group")
    intent = q158["execute"]["preview_enhancement_grant"]
    V.need(intent.get("rule") == {"binding_ordinal": 0} and "group" not in intent and "target" not in intent, "explicit_RULE_scope_only")
    V.validate_permissions(intent["permissions"]); V.validate_permissions(review["permissions"]); V.validate_permissions(record["permissions"])
    profile, revision = arm["fixture_profile_id"], review["configuration_revision"]
    V.need(profile == request["profile_id"] == choices["profile_id"] == intent["profile_id"] == review["profile_id"] == record["source"]["profile_id"] == confirmed["profile_id"] == revoked["profile_id"], "grant_exact_profile")
    V.need(revision == request["expected_configuration_revision"] == choices["configuration_revision"] == intent["expected_configuration_revision"] == record["source"]["configuration_revision"] and
           intent["catalog_identity_sha256"] == choices["catalog_identity_sha256"] and intent["expected_state_version"] == choices["source_state_version"], "grant_configuration_catalog_state_fence")
    V.need(set(review["scope"]) == {"rule"} and record["scope"] == review["scope"], "confirmed_exact_review_scope")
    scope = review["scope"]["rule"]
    for key in ("rule_space", "rule_fingerprint", "kind", "original_adapter"):
        V.need(scope[key] == rule[key], "review_actual_rule_descriptor")
    V.need(scope.get("binding_ordinal", 0) == 0 and scope.get("value", "") == "" and scope["original_adapter_type"] == "group" and
           scope["original_group"]["name"] == "Review", "review_original_group_anchor")
    V.need(q159["execute"]["confirm_enhancement_grant"] == {
        "profile_id": profile, "review_id": review["review_id"], "review_sha256": review["review_sha256"],
        "expected_collection_revision": review["collection_revision"], "expected_slot_revision": review["slot_revision"]}, "Confirm_exact_review_CAS")
    V.need(q159["mutation_ref"]["created_unix_ms"] < review["valid_until_unix_ms"] and slot["desired_state"] == confirmed["desired_state"] == "active" and
           record["origin"] == "explicit_review_confirm" and record["record_id"] == confirmed["record_id"] == revoked["record_id"] and
           record["identity_sha256"] == confirmed["record_sha256"] == revoked["record_sha256"] and record["revision"] == confirmed["revision"], "live_current_explicit_record")
    revoke = q160["execute"]["revoke_enhancement_grant"]
    V.need(revoke["profile_id"] == profile and revoke["record_id"] == record["record_id"] and revoke["expected_record_revision"] == record["revision"] and
           revoke["expected_record_sha256"] == record["identity_sha256"] and revoke["expected_slot_revision"] == slot["slot_revision"] and
           revoked["desired_state"] == "revoked" and revoked["revision"] > record["revision"], "cleanup_exact_record_CAS")
    V.need(q160["mutation_ref"]["created_unix_ms"] >= max(r["ended_unix_ms"] for r in arm["rows"]), "revoke_after_last_business")
    return {"choices": choices, "review": review, "record": record, "slot": slot, "rule": rule, "source_request": request}, exchanges


def source_context(arm, protocol):
    source = decode(protocol, "RouteAuthoritySource", arm["actual_source_base64"])
    network = decode(protocol, "RuntimeNetworkContextSnapshot", arm["actual_network_base64"])
    dns = decode(protocol, "RuntimeDNSCaptureSource", arm["actual_dns_base64"])
    artifact = decode(protocol, "TunnelArtifactIdentity", arm["actual_artifact_base64"])
    session = decode(protocol, "TunnelSessionCursor", arm["actual_session_base64"])
    V.need(source["profile_id"] == arm["fixture_profile_id"] and source["artifact_sha256"] == "sha256:"+artifact["config_sha256"] and
           re.fullmatch(r"rm1:[0-9a-f]{32}:[1-9][0-9]*", source["owner_epoch"]) and artifact["smart_routing"] is (arm["arm"] == "scoped_netpilot"), "actual_owner_artifact_profile")
    for name in ("android_network_generation", "revision", "dns_epoch", "route_epoch"):
        V.integer(network[name], "actual_network_generation", 1)
    V.need(network["ipv4_available"] is True and session["ref"]["opaque_id"] and session["ref"]["generation"] > 0 and session["revision"] > 0, "actual_TUN_session_IPv4")
    V.need(dns["owner_epoch"] == source["owner_epoch"] and dns["artifact_sha256"] == source["artifact_sha256"] and
           dns["android_network_generation"] == network["android_network_generation"] and dns["network_generation"] == network["revision"] and dns["dns_epoch"] == network["dns_epoch"], "actual_DNS_owner_network_source")
    prefix = f"dns-network-v1:{network['android_network_generation']}:{network['revision']}"
    V.need(dns["network_context_id"] == prefix and dns["dns_context_id"] == f"{prefix}:dns:{network['dns_epoch']}", "actual_DNS_context_ID")
    policy = decode(protocol, "RoutingPolicyBundle", arm["canonical_policy_base64"])
    if arm["arm"] == "scoped_netpilot":
        V.need(policy["mode"] == 1 and policy["built_in"] == {"id": "smart-balanced-v1", "version": 2} and policy["runtime_policy"]["enabled"] is True, "actual_default_v2_staged_policy")
    else:
        V.need(policy["mode"] == 2 and not policy["runtime_policy"].get("enabled", False) and not policy.get("dynamic_rules_enabled", False), "baseline_Core_policy_disabled")
    return source, network, dns, artifact, session


def source_entry_deadlines(entry, when):
    # The public container retains the max of several independent histories.
    # Snapshot.ObservedAt is not the observation clock of a later adoption.
    observed, until, transfer = entry["observed_at_unix_ms"], entry["valid_until_unix_ms"], entry["transfer"]
    created, transfer_until = transfer["created_at_unix_ms"], transfer["valid_until_unix_ms"]
    V.need(all(type(value) is int for value in (when, observed, until, created, transfer_until)) and
           0 < observed <= when < until and 0 < created <= when < transfer_until,
           "cache_original_observation_deadlines")
    adoptions = transfer.get("adoptions", [])
    V.need(type(adoptions) is list and len(adoptions) <= 16, "cache_bounded_original_adoptions")
    horizons, identities = [observed + 300000], set()
    for adoption in adoptions:
        at, attempt, stage = adoption["observed_at_unix_ms"], adoption["attempt_id"], adoption["stage"]
        V.need(type(at) is int and 0 < at <= when and type(attempt) is str and 0 < len(attempt) <= 256 and
               stage in ("adapter_error", "adapter_return", "transport_opened", "transport_progress", "transport_closed") and
               (attempt, stage) not in identities, "cache_original_adoption_observation")
        identities.add((attempt, stage)); horizons.append(at + 300000)
    if transfer.get("state") == "no_qualified_samples":
        # This is explicitly diagnostic history, never transfer decision credit.
        V.need(transfer.get("historical_only") is True and adoptions and transfer_until <= max(horizons[1:]),
               "cache_inert_transfer_history_deadline")
    else:
        V.need(transfer_until <= created + 300000, "cache_original_transfer_deadline")
    horizons.append(transfer_until)
    V.need(until <= max(horizons), "cache_unexplained_retention_extension")


def source_entry(entry, grant_value, context, installed, when, *, allow_pending=False):
    source, network, dns, _, _ = context
    g = grant_value; s = entry["source"]
    expected = {"configuration_revision": g["review"]["configuration_revision"], "catalog_identity_sha256": g["choices"]["catalog_identity_sha256"],
                "record_sha256": g["record"]["identity_sha256"], "scope_sha256": g["review"]["scope_sha256"],
                "rule_space": g["rule"]["rule_space"], "binding_ordinal": 0, "rule_fingerprint": g["rule"]["rule_fingerprint"],
                "original_adapter": "Review", "network_context_id": installed["network_context_id"], "dns_context_id": dns["dns_context_id"],
                "publication": {"owner_epoch": source["owner_epoch"], "artifact_sha256": source["artifact_sha256"], "native_epoch": installed["native_epoch"],
                                "rule_revision": installed["rule_revision"], "proxy_revision": installed["proxy_revision"]}}
    V.need(entry["record_id"] == g["record"]["record_id"] and all(s.get(k, 0 if k == "binding_ordinal" else None) == v for k, v in expected.items()) and set(s) <= set(expected), "cache_full_record_scope_configuration_catalog_publication_network_DNS")
    source_entry_deadlines(entry, when)
    observed = entry["observed_at_unix_ms"]
    V.need(g["record"]["created_at_unix_ms"] <= when and
           (g["record"].get("expires_at_unix_ms", 0) == 0 or when < g["record"]["expires_at_unix_ms"]) and
           installed["valid_until_unix_ms"] > when, "grant_original_deadline_not_renewed")
    current = entry["transfer"]["current"]
    # Final snapshot fencing may deliberately scrub these optional flags to
    # unknown. Retain that original page, but never credit or combine it with
    # another page. An explicit false is a failed fence, not a pending read.
    flags = ("source_current", "permission_current")
    V.need(all(name not in current or current[name] is True for name in flags) and
           ("receipt_custody_current" not in current or type(current["receipt_custody_current"]) is bool) and
           observed <= current["observed_at_unix_ms"] <= when+1, "normal_adoption_current_source_permission_not_trial_custody")
    known = all(current.get(name) is True for name in flags) and type(current.get("receipt_custody_current")) is bool
    V.need(allow_pending or known, "normal_adoption_current_source_permission_not_trial_custody")
    paths = entry.get("paths", [])
    V.need(1 <= len(paths) <= 3 and all(0 <= p.get("retained_event_count", 0) <= 16 for p in paths), "bounded_paths_events")


def native_observed_host(metadata):
    if (metadata.get("network") == "tcp" and metadata.get("routeTargetHostSource") == "sniffed" and
            metadata.get("routeTargetHostConfidence") == "observed"):
        host = metadata.get("sniffHost")
        V.need(isinstance(host, str) and bool(host.strip()), "confirmed_TCP_sniff_host_nonempty")
        return host
    return metadata["host"]


def native_flow(row, peer, context, rule, protocol):
    source = context[0]; flow = row["native_flow"]; value = flow["connection"]; m = value["metadata"]
    V.need(flow["actual_native_owner"]["owner_epoch"] == source["owner_epoch"] and flow["actual_native_owner"]["artifact_sha256"] == source["artifact_sha256"], "live_actual_native_owner")
    V.need(m["type"].lower() == "tun" and m["network"] == "tcp" and int(m["sourcePort"]) == row["application_local_port"] and
           int(m["destinationPort"]) == urlsplit("https://"+row["authority"]).port and native_observed_host(m) == urlsplit("https://"+row["authority"]).hostname, "actual_application_socket_target_TUN_flow")
    V.need(m["routeOriginalAdapter"] == "Review" and m["routeResolutionMode"] == "rule" and m["routeResolutionKind"] == "profile_fallback" and
           m["routeRuleIndexKnown"] is True and m["routeRuleSpace"] == "main" and int(m.get("routeRuleIndex", 0)) == 0 and
           m["routeRuleFingerprint"] == rule["fingerprint"] and int(m["routeAuthorityEpoch"]) == rule["native_epoch"] and
           m["routeAuthorityRuleRevision"] == rule["rule_revision"] and m["routeAuthorityProxyRevision"] == rule["proxy_revision"], "native_actual_MATCH_source_rule_revisions")
    V.need(m["routeTargetOriginalIP"] == peer["direct_ipv4"] and not m.get("routeTargetDestinationIsFakeIP", False) and
           row["vpn_dns_process_unbound"] is True and row["vpn_dns_network_handle"] > 0 and row["vpn_dns_answers"] and
           set(row["vpn_dns_answers"]) == {peer["direct_ipv4"]}, "actual_unbound_VPN_DNS_nonlocal_target")
    V.need(decode(protocol, "RouteAuthoritySource", flow["owner_source_base64"]) == context[0], "flow_owner_source_copy_join")
    V.need(row["started_unix_ms"]-250 <= milliseconds(value["start"]) <= row["ended_unix_ms"], "native_flow_actual_business_window")
    chain = value["chains"]
    V.need(("DIRECT" if row["server_response"]["egress"] == "DIRECT" else "controlled-proxy") in chain, "native_actual_chain_matches_independent_egress")


def response_identity(value, pair, request_id, target, scope):
    fields = {"run_id", "request_id", "target", "scope", "egress", "connection_id", "observed_peer", "observed_local", "payload", "payload_sha256"}
    V.need(set(value) <= fields and value["run_id"] == pair and value["request_id"] == request_id and value["target"] == target and
           value["scope"] == scope and value["egress"] in ("DIRECT", "CONTROLLED_PROXY"), "physical_response_exact_identity")
    payload = (f"netpilot-targetlab-v1:{pair}:{target}:{request_id}\n")*64
    V.need(value["payload"] == payload and value["payload_sha256"] == V.sha(payload), "physical_response_whole_payload")
    V.socket(value["observed_peer"]); V.socket(value["observed_local"])
    V.need(bool(value.get("connection_id")) == (value["egress"] == "CONTROLLED_PROXY"), "actual_response_proxy_presence")


def proxy_join(value, authority, scope, proxies):
    matches = [x for x in proxies if x["connection_id"] == value["connection_id"]]
    V.need(len(matches) == 1, "physical_unique_proxy_connection")
    receipt = matches[0]
    V.need(receipt["authority"] == authority and receipt["scope"] == scope and receipt["outcome"] == "connected" and
           receipt["outbound_local"] == value["observed_peer"] and receipt["outbound_remote"] == value["observed_local"], "physical_exact_proxy_outbound_source_socket")
    V.socket(receipt["observed_client"])
    return receipt


def response(row, peer, sources, proxies, used):
    request_id = row["request_id"]
    matching = [x for x in sources if x["response"]["request_id"] == request_id]
    V.need(request_id not in used, "duplicate_client_request_ID"); used.add(request_id)
    V.need(row["worker_terminated"] is True and row["plain_socket_closed"] is True and row["business_retries"] == 0, "request_worker_transport_closed_no_retry")
    maximum = 5000 if row["scope"] == "calibration" else 15000
    V.integer(row["elapsed_ms"], "original_request_absolute_budget", 0, maximum)
    V.need(row["started_unix_ms"] <= row["ended_unix_ms"], "request_actual_time_window")
    if not row["complete"]:
        V.need(not matching, "failed_client_must_not_hide_origin_completion")
        if row["outcome"] == "proxy_denied":
            V.need(row["connect_status"] == 502 and re.fullmatch(r"[0-9a-f]{32}", row["proxy_connection_id"]), "typed_CONNECT502_ID")
            denial = [p for p in proxies if p["connection_id"] == row["proxy_connection_id"]]
            V.need(len(denial) == 1 and denial[0]["scope"] == "calibration" and denial[0]["authority"] == row["authority"] and
                   denial[0]["outcome"] == "denied_before_connect" and not denial[0].get("outbound_local") and not denial[0].get("outbound_remote"), "independent_denial_zero_upstream")
            V.socket(denial[0]["observed_client"])
        return None
    body = V.b64(row["body_base64"], 65536); value = V.json_bytes(body)
    V.need(row["outcome"] == "complete" and row["http_status"] == 200 and row["content_length"] == row["body_bytes"] == len(body) and row["response_eof"] is True and
           row["tls_verified"] is True and row["tls_leaf_sha256"] == peer["tls_leaf_sha256"] and row["body_sha256"] == V.sha(body), "whole_verified_TLS_HTTP_body_length_hash_EOF")
    response_identity(value, peer["pair_id"], request_id, row["target"], row["scope"])
    V.need(row["server_response"] == value and len(matching) == 1 and matching[0]["response"] == value and
           matching[0]["method"] == "GET" and matching[0]["body_bytes"] == len(body) and matching[0]["body_sha256"] == V.sha(body), "independent_source_complete_body_exact_once")
    if value["egress"] == "CONTROLLED_PROXY":
        V.need(re.fullmatch(r"[0-9a-f]{32}", value["connection_id"]), "actual_proxy_connection_ID")
        proxy_join(value, row["authority"], row["scope"], proxies)
        if row["scope"] == "calibration":
            V.need(row["connect_status"] == 200 and row["proxy_connection_id"] == value["connection_id"], "calibration_actual_CONNECT_origin_join")
    else:
        port = urlsplit("https://"+row["authority"]).port
        V.need(not value.get("connection_id") and value["observed_local"] == f"{peer['origin_ipv4']}:{port}", "actual_frozen_origin_socket")
        if row["scope"] == "calibration":
            V.need(row["client_peer"] == f"{peer['direct_ipv4']}:{port}", "calibration_actual_nonlocal_public_peer")
    return value


def causal_health(envelope, global_run, pair_id, arm_run, manifest_sha):
    """Original producer snapshots bracket new health without comparing clocks."""
    V.need(envelope["schema_version"] == 1 and envelope["pair_id"] == pair_id and
           envelope["arm_run_id"] == arm_run == A.arm_id(global_run, pair_id, "native_fallback") and
           envelope["manifest_sha256"] == manifest_sha, "health_exact_batch_pair_arm_manifest")
    proof = envelope["causal_health"]
    V.need(proof["schema_version"] == 1, "health_causal_schema")
    decoded = []
    for name in ("baseline_snapshot", "pre_business_snapshot", "awaiting_checkpoint"):
        raw = V.b64(proof[name+"_base64"], 4*1024*1024)
        V.need(V.sha(raw) == proof[name+"_sha256"], "health_original_"+name+"_hash")
        decoded.append(V.json_bytes(raw))
    baseline, after, checkpoint = decoded
    for value in (baseline, after):
        V.need(value["schema_version"] == 1 and value["pair_id"] == pair_id and
               value["manifest_sha256"] == manifest_sha and value["resources"]["close_requested"] is False and
               value["resources"]["close_completed"] is False, "health_same_live_peer_snapshots")
    V.need(baseline["snapshot_name"] == "baseline-"+pair_id and baseline["source_receipts"] == [] and
           baseline["proxy_receipts"] == [], "health_fresh_empty_baseline_before_all_pair_arms")
    V.need(re.fullmatch("health-"+arm_run+r"-[1-9][0-9]*", after["snapshot_name"]) and
           after["source_receipts"] == envelope["source_receipts"] and after["proxy_receipts"] == envelope["proxy_receipts"],
           "health_unmodified_original_pre_business_arrays")
    V.need(checkpoint["run_id"] == arm_run and checkpoint["global_run_id"] == global_run and checkpoint["pair_id"] == pair_id and
           checkpoint["arm"] == "native_fallback" and checkpoint["manifest_sha256"] == manifest_sha and
           checkpoint["checkpoint"] == "awaiting_owned_native_health_receipt_snapshot_before_business" and
           checkpoint["rows"] and all(r["outcome"] == "not_started" and r["complete"] is False for r in checkpoint["rows"]),
           "health_original_current_arm_awaiting_before_any_business")
    for key in ("fixture_profile_id", "fixture_content_sha256", "actual_session_base64", "actual_artifact_base64", "actual_source_base64"):
        V.need(isinstance(checkpoint[key], str) and checkpoint[key], "health_current_producer_"+key)
    producer = proof["producer_process"]
    V.integer(producer["pid"], "health_actual_producer_pid", 1)
    V.integer(producer["start_ticks"], "health_actual_producer_start_ticks", 1)
    V.need(producer["boot_id"], "health_actual_producer_boot")
    receipts = [s for s in after["source_receipts"] if s["response"].get("scope") == "health_check"]
    V.need(len(receipts) == 2 and len({s["response"]["request_id"] for s in receipts}) == 2 and
           {s["response"]["egress"] for s in receipts} == {"DIRECT", "CONTROLLED_PROXY"}, "health_exact_two_new_native_paths")
    business_ids = {r["request_id"] for r in checkpoint["rows"]}
    V.need(not any(s["response"]["request_id"] in business_ids for s in after["source_receipts"]), "health_snapshot_before_original_business_dispatch")
    return baseline, after, checkpoint


def health(arm, peer, manifest, sources, proxies):
    verified = arm["native_health_before_business"]
    receipts = verified["source_receipts"]
    V.need(0 <= verified["verified_before_elapsed_ms"] <= min(r["started_elapsed_ms"] for r in arm["rows"]),
           "health_verified_before_business_same_device_monotonic_clock")
    final_health = [s for s in sources if s["response"].get("scope") == "health_check"]
    V.need(len(receipts) == 2 and receipts == final_health[:2] and len({s["response"]["request_id"] for s in receipts}) == 2 and
           {s["response"]["egress"] for s in receipts} == {"DIRECT", "CONTROLLED_PROXY"}, "actual_two_path_native_health_before_business")
    V.need(len({s["response"]["request_id"] for s in final_health}) == len(final_health), "native_health_unique_original_request_IDs")
    authority = urlsplit(manifest["native_health_url"]).netloc
    # Native fallback may recheck its configured URL after a failed dial. The
    # original two-path prebusiness proof remains exact; later producer rows
    # are separately validated and retained in the full source/proxy costs.
    for index, receipt in enumerate(final_health):
        value = receipt["response"]
        V.need(receipt["method"] in ("HEAD", "GET") and re.fullmatch(r"health-[0-9a-f]{32}", value["request_id"]), "native_health_actual_method_nonce")
        V.need(index < 2 or receipt["method"] == "HEAD", "later_native_health_actual_HEAD")
        response_identity(value, peer["pair_id"], value["request_id"], "health", "health_check")
        keys = ["run_id", "request_id", "target", "scope", "egress"]+(["connection_id"] if value.get("connection_id") else [])+[
            "observed_peer", "observed_local", "payload", "payload_sha256"]
        body = V.go_json({key: value[key] for key in keys})
        V.need(receipt["body_bytes"] == len(body) and receipt["body_sha256"] == V.sha(body), "native_health_original_body_hash")
        if value["egress"] == "CONTROLLED_PROXY":
            proxy_join(value, authority, "business", proxies)
        else:
            V.need(not value.get("connection_id") and value["observed_local"] == f"{peer['origin_ipv4']}:{urlsplit(manifest['native_health_url']).port}", "native_health_frozen_direct_origin")


def health_snapshot_in_final(snapshot, sources, proxies):
    # Both arrays are append-only observations from the same original producer.
    # An unordered subset would admit replacement/reordered prebusiness proof.
    V.need(sources[:len(snapshot["source_receipts"])] == snapshot["source_receipts"] and
           proxies[:len(snapshot["proxy_receipts"])] == snapshot["proxy_receipts"],
           "health_original_prebusiness_source_proxy_prefix_retained")


def origin_requests(sources, used):
    ordinary = [s for s in sources if s["response"]["scope"] != "health_check"]
    V.need(all(s["method"] == "GET" for s in ordinary) and len({s["response"]["request_id"] for s in ordinary}) == len(ordinary) and
           {s["response"]["request_id"] for s in ordinary} <= used, "no_extra_replayed_origin_business_or_calibration")


def normalized_facts(entry):
    result = deepcopy(entry)
    result.get("transfer", {}).get("current", {}).pop("observed_at_unix_ms", None)
    return result


def measurements(rows):
    groups = {}
    for row in rows:
        cell = row["cell"]
        key = "/".join((cell["scenario"], cell["arm"], cell["phase"], cell["target"]))
        groups.setdefault(key, []).append(row)
    result = {}
    for key, items in sorted(groups.items()):
        waits = sorted(item["elapsed_ms"] for item in items)
        complete = [item for item in items if item["complete"]]
        percentile = lambda p: waits[max(0, math.ceil(len(waits)*p)-1)]
        result[key] = {"scheduled": len(items), "complete": len(complete), "failed": len(items)-len(complete),
                       "completion_percent": 100*len(complete)/len(items), "all_scheduled_wait_p50_ms": percentile(.5),
                       "all_scheduled_wait_p95_ms": percentile(.95), "percentile_method": "nearest_rank_including_original_failures",
                       "accepted_scoped_failed_attempts": sum(item.get("scoped_learning", {}).get("failed_attempts", 0) for item in items)
                       if items[0]["cell"]["arm"] == "scoped_netpilot" else None}
    return result


def key_values(raw):
    result = {}
    for line in raw.decode().splitlines():
        key, separator, value = line.partition("=")
        V.need(separator == "=" and key not in result and value, "original_key_value_receipt")
        result[key] = value
    return result


def provenance_files(directory, batch, provenance):
    """Retained build/installed bytes; no rehash of today's source into old proof."""
    build_raw = A.bounded_file(directory/"build-evidence.txt", 65536)
    build = key_values(build_raw)
    V.need(build["schema"] == "netpilot.android-debug-build-evidence.v2" and build["app_apk_sha256"] == batch["main_apk_sha256"] and
           build["test_apk_sha256"] == batch["test_apk_sha256"] and build["source_sha256"] == provenance["build_source_sha256"] and
           build["aar_abi"] == "arm64-v8a" and build["target_platform"] == "android-arm64", "retained_build_source_APK_tuple")
    for name in ("source-before.sha256", "source-after.sha256"):
        V.need(A.bounded_file(directory/name, 65536).decode().split()[0] == build["source_sha256"], "original_build_before_after_source_unchanged")
    for role, key in (("main", "app_apk"), ("test", "test_apk")):
        path = Path(build[key+"_path"])
        V.need(not path.is_absolute() and ".." not in path.parts, "retained_artifact_safe_relative_path")
        artifact = A.ROOT/path
        V.need(artifact.resolve().is_relative_to(A.ROOT.resolve()) and V.sha(A.bounded_file(artifact, 512*1024*1024)) == build[key+"_sha256"], "actual_retained_APK_bytes")
        raw = A.bounded_file(directory/(role+"-installed.txt"), 65536)
        evidence = key_values(raw)
        V.need(V.sha(raw) == provenance[role+"_installed_proof_sha256"] and evidence["android_installed_apk_contract"] == "passed" and
               evidence["android_installed_apk_hash_source"] == "device_toybox_sha256sum" and evidence["android_installed_apk_serial"] == provenance["device_serial"] and
               evidence["android_installed_apk_package"] == ("app.netpilot.android" if role == "main" else "app.netpilot.android.test") and
               evidence["android_installed_apk_sha256"] == build[key+"_sha256"] and evidence["android_installed_apk_device_path"].endswith("/base.apk"), "actual_current_device_side_APK_bytes_join")
    frozen = V.read_json(directory/"frozen-plan.json")
    V.need(frozen["global_run_id"] == batch["global_run_id"] and frozen["mode"] == batch["mode"] and frozen["input_sha256"] == provenance["input_sha256"] and
           frozen["formal_proof"] is False and frozen["pairs"] == A.planned(batch["global_run_id"], batch["mode"]), "original_peer_plan_frozen_before_dispatch")


def instrumentation_verdict(directory):
    # Reuse the established one-test oracle. Android repeats class/test fields
    # at start and finish; only the terminal markers must occur exactly once.
    name = "netpilot_existing_one_instrumentation_test"
    spec = importlib.util.spec_from_file_location(name, A.ROOT/"scripts/assert_android_instrumentation_one_test.py")
    module = importlib.util.module_from_spec(spec); sys.modules[name] = module; spec.loader.exec_module(module)
    try:
        module.verify_one_test(directory/"instrumentation.txt", run_marker_path=directory/"instrumentation-start.marker",
                               expected_class=CLASS, expected_test=TEST)
    except module.InstrumentationVerificationError as error:
        raise V.Rejected("original_one_test_identity_verdict_and_marker") from error


def scoped_rows(arm, g, context, protocol, seen):
    installed = decode(protocol, "ScopedEnhancementExecutionStatus", arm["installed_scoped_base64"])
    source, network, _, _, _ = context
    V.need(installed["installed"] is True and installed["current"] is True and installed["scope_count"] == 1 and
           installed["owner_epoch"] == source["owner_epoch"] and installed["loaded_artifact_sha256"] == source["artifact_sha256"] and
           installed["android_network_generation"] == network["android_network_generation"] and installed["network_generation"] == network["revision"] and
           installed["dns_epoch"] == network["dns_epoch"] and installed["route_epoch"] == network["route_epoch"], "actual_installed_current_source_network_scope")
    pages = []
    for record in arm["cache_page_exchanges"]:
        op, q, answer, page = wire(record, protocol, seen)
        V.need(op == "read_runtime_enhancement_target_cache", "original_OP162_only")
        request = q["execute"][op]
        V.need("first" in request and request["first"]["profile_id"] == arm["fixture_profile_id"] and request["first"]["page_size"] == 2 and
               page.get("complete") is True and not page.get("next_page_token") and page.get("next_offset", 0) == page.get("total_entries", 0) == len(page.get("entries", [])) <= 1 and
               page["selected_target"] == request["first"]["target"] and page["profile_id"] == arm["fixture_profile_id"], "single_target_immutable_OP162_page")
        V.need(page["snapshot_id"] and page["cache_revision"] and page["read_revision"] and page["snapshot_unix_ms"] <= answer["completed_unix_ms"], "actual_OP162_snapshot_revision_time")
        for entry in page.get("entries", []):
            source_entry(entry, g, context, installed, page["snapshot_unix_ms"], allow_pending=True)
        pages.append((record, answer, page))
    previous, previous_adoptions = {}, {}
    for row_index, row in enumerate(arm["rows"]):
        identity = {"kind": "domain", "value": urlsplit("https://"+row["authority"]).hostname,
                    "port": urlsplit("https://"+row["authority"]).port, "protocol": "tcp", "family": "any"}
        learning = row["scoped_learning"]; entry = decode(protocol, "RuntimeEnhancementTargetCacheEntry", learning["entry_base64"])
        matches = [(a, p) for record, a, p in pages if not record.get("other_target") and p.get("entries") == [entry] and
                   row["ended_unix_ms"] <= p["snapshot_unix_ms"] <= row["ended_unix_ms"]+8000]
        V.need(len(matches) == 1 and entry["target"] == identity, "original_OP162_exact_row_learning_join")
        source_entry(entry, g, context, installed, matches[0][1]["snapshot_unix_ms"])
        all_adoptions = entry["transfer"].get("adoptions", [])
        old = previous_adoptions.get(row["cell"]["target"], {})
        indexed = {(a["attempt_id"], a["stage"]): a for a in all_adoptions}
        V.need(len(indexed) == len(all_adoptions) <= 16 and all(indexed.get(key) == value for key, value in old.items()), "prior_attempt_facts_immutable_no_replay")
        fresh = [value for key, value in indexed.items() if key not in old and row["started_unix_ms"]-250 <= value["observed_at_unix_ms"] <= row["ended_unix_ms"]+2000]
        closed = [a for a in fresh if a["stage"] == "transport_closed"]
        failures = {a["attempt_id"] for a in fresh if a["stage"] == "adapter_error"}
        V.need(len(closed) == 1 and closed[0]["attempt_id"] == learning["terminal_attempt_id"] and len(failures) == learning["failed_attempts"], "single_original_terminal_adoption_and_failure_count")
        success = closed[0]; selection = success["selection"]
        expected = "DIRECT" if row["cell"]["target"] == "A" else "controlled-proxy"
        V.need(expected in success["adapter_chain"] and success["upload_bytes"] > 0 and success["download_bytes"] >= row["body_bytes"] and
               not selection.get("trial_identity_sha256") and not selection.get("comparison_identity_sha256"), "normal_original_business_adoption_not_trial_or_body_completion_claim")
        if row["cell"]["target"] == "B":
            V.need(not failures, "healthy_B_no_new_failure")
        elif row["cell"]["phase"] == "cold":
            V.need(len(failures) == 1 and selection["actual_attempt_lane"] == "ordered_prebusiness_fallback", "A_actual_cold_failure_then_allowed_DIRECT")
        else:
            V.need(not failures and selection["actual_attempt_lane"] == "rank_selected" and selection["rank_basis"] != "original_rule_preferred" and
                   selection["selected_candidate_identity"] == success["candidate_identity"], "A_warm_own_valid_evidence_reduces_failures")
        next_business_start = arm["rows"][row_index+1]["started_unix_ms"] if row_index+1 < len(arm["rows"]) else None
        for other, old_entry in previous.items():
            if other == row["cell"]["target"]:
                continue
            # A later business row may legitimately update this other target.
            # Only a whole response completed before that row belongs to this check.
            reads = [p for record, answer, p in pages if record.get("other_target") == other and
                     row["ended_unix_ms"] <= p["snapshot_unix_ms"] <= row["ended_unix_ms"]+8000 and
                     (next_business_start is None or answer["completed_unix_ms"] <= next_business_start) and
                     len(p.get("entries", [])) == 1 and
                     p["entries"][0]["transfer"]["current"].get("source_current") is True and
                     p["entries"][0]["transfer"]["current"].get("permission_current") is True and
                     type(p["entries"][0]["transfer"]["current"].get("receipt_custody_current")) is bool]
            V.need(len(reads) == 1 and len(reads[0].get("entries", [])) == 1 and normalized_facts(reads[0]["entries"][0]) == normalized_facts(old_entry), "E3_other_target_counters_priors_deadlines_source_unchanged")
        previous[row["cell"]["target"]] = entry
        previous_adoptions[row["cell"]["target"]] = indexed
    return {"fingerprint": g["rule"]["rule_fingerprint"], "native_epoch": installed["native_epoch"],
            "rule_revision": installed["rule_revision"], "proxy_revision": installed["proxy_revision"]}


def expected_yaml_for_batch(batch, manifest, fallback=False):
    return A.expected_yaml(manifest, fallback, tls_identity_evidence=A.physical_tls_identity_evidence(batch))


def arm_report(arm, pair, peer, manifest, sources, proxies, protocol, used, seen, batch):
    expected_rows = [cell for cell in pair["cells"] if cell["arm"] == arm["arm"]]
    V.need(arm["pair_id"] == pair["pair_id"] and arm["scenario"] == pair["scenario"] and arm["block"] == pair["block"] and
           [row["cell"] for row in arm["rows"]] == expected_rows, "complete_exact_scheduled_rows_no_failure_removal")
    V.need(arm["cleanup"] == "passed" and arm["original_profiles_preserved"] is True and arm["experiment_passed"] is True and arm["formal_proof"] is False and not arm.get("failure_class"), "actual_arm_success_owned_cleanup_originals_preserved")
    V.integer(arm["arm_elapsed_ms"], "actual_arm_180second_budget", 0, 180000)
    final = arm["final_runtime_diagnostic"]
    V.need(final["lifecycle_state"] == "TUNNEL_LIFECYCLE_STATE_STOPPED" and all(final[k] is False for k in (
        "host_runtime_active", "ingress_active", "control_endpoint_active", "service_present", "data_plane_resources_present", "native_resources_present", "worker_operation_active", "worker_restart_required", "public_worker_busy")) and
        final["worker_accepted_operations"] == 0 and final["data_plane_resources_known"] is True and final["native_resources_known"] is True, "actual_STOP_zero_resources_workers")
    for key in ("before_cost", "after_cost"):
        cost = arm[key]
        for field in ("process_cpu_ms", "pss_kib", "native_heap_bytes", "fd_count", "thread_count"):
            V.integer(cost[field], "actual_device_cost_observation", 0)
        V.need(cost["energy_measured"] is False, "do_not_invent_energy_measurement")
    g, exchanges = grant(arm, protocol, seen); context = source_context(arm, protocol)
    yaml = expected_yaml_for_batch(batch, manifest, arm["arm"] == "native_fallback")
    V.need(arm["fixture_content_sha256"] == "sha256:"+V.sha(yaml) and arm["original_yaml_sha256"] == V.sha(expected_yaml_for_batch(batch, manifest)), "original_scoped_exact_YAML_fallback_only_declared_difference")
    append = [q["execute"]["put_profile_content"]["append"] for _, op, q, _, _ in exchanges if op == "put_profile_content" and "append" in q["execute"][op]]
    V.need(len(append) == 1 and append[0].get("offset", 0) == 0 and append[0]["chunk"] == yaml and
           append[0]["chunk_sha256"] == "sha256:"+V.sha(yaml) and append[0]["lease"]["descriptor"]["content_sha256"] == arm["fixture_content_sha256"], "actual_staged_original_YAML_bytes_no_business_exception")
    scope = [q["execute"]["update_app_vpn_scope"] for _, op, q, _, _ in exchanges if op == "update_app_vpn_scope"]
    V.need(len(scope) == 1 and scope[0]["profile_id"] == arm["fixture_profile_id"] and scope[0]["scope"]["mode"] == 2 and scope[0]["scope"]["package_names"] == ["app.netpilot.android"], "actual_owned_application_scope_only")
    targets = {(t["scope"], t["name"]): t for t in manifest["targets"]}
    calibration = arm["calibration_rows"]
    V.need(len(calibration) == 10 and {(r["target"], r["calibration_proxy"]) for r in calibration} ==
           {(name, proxy) for name in ("alpha", "beta", "gamma", "delta", "health") for proxy in (False, True)}, "all_ten_calibration_cells")
    for row in calibration:
        expected_id = "cal-"+V.sha(f"{arm['global_run_id']}/{pair['pair_id']}/{arm['arm']}/{row['target']}/{str(row['calibration_proxy']).lower()}")[:32]
        V.need(row["scope"] == "calibration" and row["request_id"] == expected_id and row["authority"] == urlsplit(targets["calibration", row["target"]]["url"]).netloc, "actual_independent_calibration_identity")
        success = not (row["target"] == "alpha" and row["calibration_proxy"] or row["target"] == "beta" and not row["calibration_proxy"])
        result = response(row, peer, sources, proxies, used)
        V.need(row["complete"] is success and (result is not None) is success, "calibration_actual_condition_required")
        if not success:
            V.need(row["outcome"] == ("proxy_denied" if row["calibration_proxy"] else "tcp_refused"), "calibration_refusal_not_timeout")
        else:
            V.need(result["egress"] == ("CONTROLLED_PROXY" if row["calibration_proxy"] else "DIRECT"), "calibration_actual_path")
    if g:
        rule = scoped_rows(arm, g, context, protocol, seen)
    else:
        header = V.json_bytes(V.b64(arm["baseline_original_native_catalog_base64"], 65536))
        actual = arm["baseline_original_native_rule"]
        V.need(header["complete"] is True and header["loaded_artifact_sha256"] == context[0]["artifact_sha256"] and
               actual["rule_kind"].lower() == "match" and actual["original_adapter"] == "Review", "baseline_actual_native_catalog_MATCH")
        rule = {"fingerprint": actual["rule_fingerprint"], "native_epoch": header["source"]["native_epoch"],
                "rule_revision": header["source"]["rule_revision"], "proxy_revision": header["source"]["proxy_revision"]}
    if arm["arm"] == "native_fallback":
        health(arm, peer, manifest, sources, proxies)
    for row in arm["rows"]:
        target = "alpha" if row["cell"]["target"] == "A" else "beta"
        V.need(row["scope"] == "business" and row["target"] == target and row["request_id"] == row["cell"]["request_id"] and
               row["authority"] == urlsplit(targets["business", target]["url"]).netloc, "business_actual_scheduled_target")
        result = response(row, peer, sources, proxies, used)
        complete = arm["arm"] == "scoped_netpilot" or target == "beta"
        V.need(row["complete"] is complete, "calibrated_business_result_remains_denominator")
        if result:
            V.need(result["egress"] == ("DIRECT" if target == "alpha" else "CONTROLLED_PROXY"), "business_actual_expected_egress")
            native_flow(row, peer, context, rule, protocol)


def verify(directory, descriptor, *, require_full=False):
    directory = Path(directory); protocol = V.Protocol(descriptor)
    batch_raw = A.bounded_file(directory/"batch.json"); batch = A.validate_batch(batch_raw)
    index = V.read_json(directory/"android/index.json")
    schedule_raw = A.bounded_file(directory/"android/schedule.json", 512*1024)
    schedule = V.json_bytes(schedule_raw); all_pairs = A.planned(batch["global_run_id"]); selected = A.planned(batch["global_run_id"], batch["mode"])
    V.need(schedule == {"global_run_id": batch["global_run_id"], "pairs": all_pairs} and index["schedule_sha256"] == V.sha(schedule_raw), "original_full_schedule_bytes_retained")
    V.need(index["global_run_id"] == batch["global_run_id"] and index["mode"] == batch["mode"] and index["input_sha256"] == V.sha(batch_raw) and
           index["physical_extension_sha256"] == batch["physical_extension_sha256"] and index["contract_v1_sha256"] == V.V1_SHA and index["contract_v2_sha256"] == V.V2_SHA and
           index["main_apk_sha256"] == batch["main_apk_sha256"] and index["test_apk_sha256"] == batch["test_apk_sha256"] and
           index["formal_proof"] is False and index["whole_goal"] is False, "actual_batch_index_input_APK_contract_join")
    V.need(index["planned_formal_rows"] == 480 and index["scheduled_rows"] == (480 if batch["mode"] == "full" else 24), "full_denominator_preserved_in_smoke")
    expected = [(p, arm) for p in selected for arm in p["arm_order"]]
    V.need(len(index["arms"]) == len(expected) and index["scheduled_dispatch_complete"] is True and index["android_transport_chain_passed"] is True, "all_arms_terminal_no_partial_acceptance")
    peers = {p["pair_id"]: p for p in batch["pairs"]}; by_pair = {}; seen = set(); rows = []; previous_end = 0
    for entry, (pair, arm) in zip(index["arms"], expected):
        run = A.arm_id(batch["global_run_id"], pair["pair_id"], arm)
        V.need(entry["pair_id"] == pair["pair_id"] and entry["arm"] == arm and entry["run_id"] == run and entry["state"] == "completed" and
               entry["private_checkpoint"] == f"scoped-public-learning/{run}/checkpoint.json", "actual_exact_serial_arm_identity")
        raw = A.bounded_file(directory/f"android/arms/{run}.json")
        V.need(V.sha(raw) == entry["checkpoint_sha256"], "original_arm_checkpoint_bytes_hash")
        report = V.json_bytes(raw)
        V.need(report["run_id"] == run and report["global_run_id"] == batch["global_run_id"] and report["arm"] == arm and report["mode"] == batch["mode"] and
               report["manifest_sha256"] == peers[pair["pair_id"]]["manifest_sha256"] and report["started_unix_ms"] >= previous_end, "same_batch_serial_arm_source_manifest")
        previous_end = report["updated_unix_ms"]
        by_pair.setdefault(pair["pair_id"], []).append(report); rows.extend(report["rows"])
    provenance = V.read_json(directory/"physical-preflight.json")
    selection_diagnostics = verify_instrumentation_argv(provenance, batch, V.sha(batch_raw))
    transport = provenance.get("peer_transport_kind", "local")
    V.need(transport in ("local", "ssh-exec-v1"), "known_peer_transport_only")
    if transport == "ssh-exec-v1": Remote.verify(directory, batch)
    used = set(); proxy_costs = {}
    for pair in selected:
        peer = peers[pair["pair_id"]]; manifest = A.validate_peer(peer, pair)
        actual_manifest_raw = A.bounded_file(directory/f"peer/{pair['pair_id']}/manifest.json", 256*1024)
        V.need(actual_manifest_raw == V.b64(peer["manifest_base64"], 256*1024) and
               A.bounded_file(directory/f"plans/{pair['pair_id']}/manifest.json", 256*1024) == actual_manifest_raw, "actual_peer_and_offline_frozen_manifest_bytes_equal")
        actual_peer = V.read_json(directory/f"peer/{pair['pair_id']}/peer.json")
        process = V.read_json(directory/f"peer/{pair['pair_id']}-process.json")
        V.need(actual_peer["pair_id"] == pair["pair_id"] and actual_peer["manifest_sha256"] == peer["manifest_sha256"] and
               actual_peer["ca_sha256"] == peer["ca_sha256"] and actual_peer["tls_leaf_sha256"] == peer["tls_leaf_sha256"] and
               V.pem_sha(actual_peer["leaf_certificate_pem"]) == peer["tls_leaf_sha256"] and actual_peer["listener_state"] == "running" and
               (transport == "ssh-exec-v1" or actual_peer["process"]["pid"] == process["pid"]) and
               actual_peer["process"]["start_ticks"] > 0 and actual_peer["process"]["boot_id"], "actual_owned_peer_process_leaf_manifest")
        receipts = V.read_json(directory/f"peer/{pair['pair_id']}/final-receipts.json")
        cleanup = V.read_json(directory/f"peer/{pair['pair_id']}/cleanup.json")
        V.need(receipts["schema_version"] == 1 and receipts["pair_id"] == pair["pair_id"] and receipts["manifest_sha256"] == peer["manifest_sha256"] and
               cleanup["pair_id"] == pair["pair_id"] and cleanup["cleanup_known"] is True and cleanup["stdin_reader_terminated"] is True and
               0 <= cleanup["elapsed_ms"] <= 5000 and cleanup["resources"]["close_requested"] is True and
               cleanup["resources"]["close_completed"] is True and cleanup["resources"]["active_connections"] == 0, "independent_peer_closed_complete_receipts")
        sources, proxies = receipts["source_receipts"], receipts["proxy_receipts"]
        proxy_costs[pair["pair_id"]] = {"total": len(proxies), "outcomes_by_authority": dict(sorted(
            (authority+"/"+outcome, count) for (authority, outcome), count in Counter((p["authority"], p["outcome"]) for p in proxies).items()))}
        V.need(receipts["snapshot_name"] == "final" and receipts["resources"]["close_completed"] is True and
               receipts["resources"]["active_connections"] == 0 and len(sources) <= 512 and len(proxies) <= 1024, "final_independent_receipts_after_owned_close")
        staged_raw = A.bounded_file(directory/f"staged/receipts-{pair['pair_id']}.json")
        staged = V.json_bytes(staged_raw)
        V.need(staged["source_receipts"] == sources and staged["proxy_receipts"] == proxies and staged["peer_cleanup"] == cleanup, "Android_staged_final_receipts_preserve_independent_rows")
        before = set(used)
        for report in by_pair[pair["pair_id"]]:
            if report["arm"] == "native_fallback":
                health_raw = A.bounded_file(directory/f"staged/health-{report['run_id']}.json")
                snapshot = V.json_bytes(health_raw)
                baseline, after_snapshot, awaiting = causal_health(snapshot, batch["global_run_id"], pair["pair_id"], report["run_id"], peer["manifest_sha256"])
                health_snapshot_in_final(after_snapshot, sources, proxies)
                proof = snapshot["causal_health"]; verified = report["native_health_before_business"]
                for name in ("baseline_snapshot", "pre_business_snapshot"):
                    raw_snapshot = V.b64(proof[name+"_base64"], 4*1024*1024)
                    original = V.json_bytes(raw_snapshot)
                    V.need(A.bounded_file(directory/f"peer/{pair['pair_id']}/snapshot-{original['snapshot_name']}.json") == raw_snapshot and
                           verified[name+"_sha256"] == proof[name+"_sha256"], "health_original_archived_producer_snapshot_and_Android_join")
                V.need(proof["producer_process"] == actual_peer["process"] and
                       verified["awaiting_checkpoint_sha256"] == proof["awaiting_checkpoint_sha256"] and
                       verified["source_receipts"] == [s for s in after_snapshot["source_receipts"] if s["response"].get("scope") == "health_check"] and
                       all(awaiting[k] == report[k] for k in ("fixture_profile_id", "fixture_content_sha256", "actual_session_base64", "actual_artifact_base64", "actual_source_base64")),
                       "health_current_native_producer_checkpoint_and_original_receipts")
                if transport == "ssh-exec-v1":
                    commands = [V.json_bytes(line) for line in A.bounded_file(directory/f"peer/{pair['pair_id']}/control-stdin.jsonl").splitlines()]
                    name = baseline["snapshot_name"]
                    V.need(commands[0] == {"command": "snapshot", "name": name, "request_id": name}, "health_empty_baseline_is_first_remote_producer_command")
                V.need(V.sha(health_raw) == report["native_health_snapshot_sha256"] and snapshot["arm_run_id"] == report["run_id"] and
                       snapshot["pair_id"] == pair["pair_id"] and snapshot["manifest_sha256"] == peer["manifest_sha256"] and
                       all(s in sources for s in snapshot["source_receipts"]) and all(p in proxies for p in snapshot["proxy_receipts"]), "native_health_original_independent_snapshot_preserved")
            arm_report(report, pair, peer, manifest, sources, proxies, protocol, used, seen, batch)
        origin_requests(sources, used-before)
    full = batch["mode"] == "full"
    if full:
        V.grid(rows)
    V.need(not require_full or full, "smoke_never_formal_twenty_samples")
    provenance = V.read_json(directory/"physical-preflight.json")
    V.need(provenance["schema_version"] == 1 and provenance["evidence_level"] == "actual_Android_system_TUN_controlled_nonlocal_IPv4" and
           provenance["global_run_id"] == batch["global_run_id"] and provenance["input_sha256"] == V.sha(batch_raw) and provenance["instrumentation_exit"] == 0 and
           provenance["device_serial"] and provenance["installed_main_sha256"] == batch["main_apk_sha256"] and provenance["installed_test_sha256"] == batch["test_apk_sha256"] and
           0 <= provenance["instrumentation_elapsed_ms"] <= 14400000, "actual_physical_preflight_source_APK_original_command_monotonic_budget_exit")
    provenance_files(directory, batch, provenance)
    A.bounded_file(directory/"instrumentation.txt", 32*1024*1024)
    instrumentation_verdict(directory)
    return {"schema_version": 1, "global_run_id": batch["global_run_id"], "mode": batch["mode"], "input_sha256": V.sha(batch_raw),
            "independent_android_matrix_join_passed": True, "selection_diagnostics": selection_diagnostics,
            "formal_proof": full, "accepted_full_physical_E123_matrix": full,
            "whole_goal": False, "E4e": False, "G7_dualstack": False, "energy": False,
            "scope": "actual Android controlled nonlocal IPv4 E1/E2/E3 only", "planned_formal_rows": 480, "audited_rows": len(rows),
            "measurements": measurements(rows), "all_original_proxy_costs_by_pair": proxy_costs,
            "proxy_cost_scope": "pair aggregate only; source CONNECT receipts have no timestamps/request IDs, so no invented per-business-request attribution",
            "cell_counts": dict(sorted(("/".join(key), count) for key, count in Counter((r["cell"]["scenario"], r["cell"]["arm"], r["cell"]["phase"], r["cell"]["target"]) for r in rows).items())),
            "custody_limit": "normal production OP162 plus bounded native flow/owner observations; no complete diagnostic custody claim"}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("directory", type=Path); parser.add_argument("--descriptor", type=Path, default=A.ROOT/"contracts/netpilot/v1/schema.pb")
    parser.add_argument("--require-full", action="store_true"); parser.add_argument("--out", type=Path, required=True)
    args = parser.parse_args()
    try:
        result = verify(args.directory, A.bounded_file(args.descriptor), require_full=args.require_full)
    except (V.Rejected, KeyError, TypeError, ValueError, OSError) as error:
        result = {"independent_android_matrix_join_passed": False, "formal_proof": False, "whole_goal": False,
                  "issue": str(error) if isinstance(error, V.Rejected) else type(error).__name__}
    A.write_new(args.out, V.go_json(result, sort=True))
    print(json.dumps(result))
    return 0 if result["independent_android_matrix_join_passed"] else 1


if __name__ == "__main__":
    raise SystemExit(main())
