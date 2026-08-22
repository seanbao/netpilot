#!/usr/bin/env python3
"""Fail-closed current-scoped E4e evidence joiner; never device/whole-Goal acceptance.

Read-only: no Go, SDK, native execution, network, subprocess or evidence rewrite.
Old implicit events are not an authority-compatible fallback. Raw producer
booleans are checked only alongside the actual wire/body/socket/freeze joins.
"""
from __future__ import annotations

import argparse
import base64
from datetime import datetime, timezone
import ipaddress
import json
from pathlib import Path
import re
import statistics

try:
    from scripts.targetlab.verify_scoped_authority_fair20_report import (
        Protocol, Rejected, need, integer, sha, go_json, json_bytes, read_json,
    )
except ModuleNotFoundError:
    from verify_scoped_authority_fair20_report import (
        Protocol, Rejected, need, integer, sha, go_json, json_bytes, read_json,
    )

REPO = Path(__file__).resolve().parents[2]
CONTRACTS = {
    "proxy_to_direct": ("e4e_independent_native_contract.json", "7f47ecf236b3fea43dedc0cc920f987ef065cdab6593a0f1f90d0ce6a751978a"),
    "direct_to_proxy": ("e4e_independent_native_reverse_contract.json", "2f9fdaabb1efb82672ee0c7fd18ceeb338174609c01b0d690c2ffcbd30821ef6"),
}
NEGATIVE_CONTRACT = ("e4e_independent_native_negative_contract.json", "cee6cdcccaecb2d7c112c598268801d604f4a4382ca0b92c58f1e401f4374d00")
NEGATIVE_CONDITIONS = {
    "equal_paths": {"source_chunk_delay_us": 62500, "client_chunk_delay_us": 0, "require_three_trials": True},
    "origin_limited": {"source_chunk_delay_us": 125000, "client_chunk_delay_us": 0, "require_three_trials": True},
    "application_limited": {"source_chunk_delay_us": 0, "client_chunk_delay_us": 125000, "require_three_trials": False},
}
ARMS = ("raw_direct", "original_yaml", "native_fallback", "default_netpilot", "native_direct")
BODY = b"actual measured download content\n" * 32768
BODY_SHA = "a6e806e7b04f7d732128fb6ada106a98e149f92fada3c89c089b36942bc6c962"
MAIN_IDS = ("cold", "learning-baseline-1", "learning-baseline-2",
            "learning-trial-0", "learning-trial-1", "learning-trial-2", "warm")
PAGE_LABELS = ("trial-issued", "trial-complete-0", "trial-complete-1",
               "trial-complete-2", "comparison-ready", "warm-adopted", "after-held")
NEGATIVE_PAGE_LABELS = ("negative-baselines", "negative-comparison-0", "negative-comparison-1",
                        "negative-comparison-2", "negative-warm", "after-held")
ADDRESSES = ["127.0.0.1/8", "198.51.100.10/32", "198.51.100.11/32",
             "198.51.100.20/32", "198.51.100.21/32", "198.51.100.53/32", "::1/128"]
SOURCE_DIRS = ("cmd", "internal", "mobile", "third_party/mihomo", "contracts/netpilot/v1", "fixtures", "scripts")
MAX_FILE = 256 * 1024 * 1024
HASH = re.compile(r"[0-9a-f]{64}")
ORIGINAL_YAML = """mode: rule
dns:
  enable: true
  ipv6: false
  nameserver: [udp://198.51.100.53:53]
  default-nameserver: [198.51.100.53]
proxies:
  - name: test-node
    type: http
    server: 198.51.100.20
    port: 3128
proxy-groups:
  - name: AUTO
    type: select
    proxies: [test-node]
rules:
  - DOMAIN,download.example,AUTO
  - DOMAIN,proxy-only.example,AUTO
  - MATCH,REJECT
"""


def raw_file(directory, name, limit=MAX_FILE):
    need(isinstance(name, str) and name and not Path(name).is_absolute(), "owned_relative_file")
    root, path = directory.resolve(), directory / name
    need(".." not in Path(name).parts and path.resolve().is_relative_to(root), "file_path_escape")
    need(all(not (directory / Path(*Path(name).parts[:i])).is_symlink()
             for i in range(1, len(Path(name).parts) + 1)), "evidence_symlink")
    need(path.is_file() and 0 < path.stat().st_size <= limit, "required_file_bound")
    return path.read_bytes()


def socket(value):
    need(isinstance(value, str) and ":" in value, "socket_tuple")
    host, port = value.rsplit(":", 1)
    host = host.strip("[]")
    try:
        ip = ipaddress.ip_address(host)
        number = int(port)
    except ValueError as exc:
        raise Rejected("socket_tuple") from exc
    need(1 <= number <= 65535, "socket_port")
    return str(ip), number


def index(rows, key, label):
    need(isinstance(rows, list), label)
    result = {row[key]: row for row in rows}
    need(len(result) == len(rows), label + "_duplicate")
    return result


def body_for(identity):
    if identity in ("other-cold", "other-warm"):
        return b"proxy-only target content"
    if identity == "held-original":
        return b"held original connection content"
    return BODY


def main_ids(negative=""):
    return ("cold", "learning-baseline-1", "learning-baseline-2", "learning-comparison-0",
            "learning-comparison-1", "learning-comparison-2", "warm") if negative else MAIN_IDS


def ids_for(arm, negative=""):
    if arm == "raw_direct":
        return ("cold", "warm")
    if arm == "default_netpilot":
        return main_ids(negative) + ("other-cold", "other-warm", "held-original")
    return ("cold", "warm", "other-cold", "other-warm", "held-original")


def contract_tuple(direction, negative=""):
    if negative:
        need(direction == "proxy_to_direct" and negative in NEGATIVE_CONDITIONS, "single_original_negative_scenario")
        return NEGATIVE_CONTRACT
    need(direction in CONTRACTS, "original_direction")
    return CONTRACTS[direction]


def validate_contract(raw, direction, negative=""):
    need(sha(raw) == contract_tuple(direction, negative)[1], "original_contract_bytes")
    spec = json_bytes(raw)
    expected_arms = list(ARMS) + (["native_proxy"] if direction == "direct_to_proxy" else [])
    need(spec["arms"] == expected_arms and spec["paired_blocks"] == spec["minimum_valid_samples_per_arm_phase"] == 20,
         "original_arms_sample_contract")
    need(spec["request_deadline_seconds"] == 24 and spec["arm_deadline_seconds"] == 95 and
         spec["run_deadline_minutes"] == 50 and spec["body_bytes"] == len(BODY) == 1081344 and
         spec["body_sha256"] == sha(BODY) == BODY_SHA, "original_budget_body_contract")
    need(spec["minimum_warm_median_reduction_percent"] == (0 if negative else 25) and
         spec["maximum_learning_downloads"] == 6 and spec["maximum_trial_downloads"] == 3 and
         spec["default_policy_id"] == "smart-balanced-v1" and spec["default_policy_version"] == 2 and
         spec["default_policy_provisioning"] == "staged_profile_import_initial_policy", "original_default_contract")
    if negative:
        need(spec["schema_version"] == 3 and spec["seed"] == 20260927 and
             spec["negative_scenarios"] == NEGATIVE_CONDITIONS and
             spec["maximum_matched_median_deviation_percent"] == spec["maximum_warm_regression_percent"] == 10,
             "original_negative_conditions_and_thresholds")
    return spec


def expected_permission(direction, named=False):
    result = {"within_original_group": False, "direct_to_proxy": direction == "direct_to_proxy",
              "proxy_to_direct": direction == "proxy_to_direct", "active_probe": False, "hedge": False}
    if named:
        result["other_group_names"] = ["AUTO"] if direction == "direct_to_proxy" else []
    return result


def der_nodes(data):
    """Bounded definite-length DER, only for leaf SAN/validity projection."""
    pos = 0
    while pos < len(data):
        need(pos + 2 <= len(data), "certificate_der_truncated")
        tag, size = data[pos], data[pos + 1]
        pos += 2
        if size & 128:
            count = size & 127
            need(1 <= count <= 4 and pos + count <= len(data), "certificate_der_length")
            size = int.from_bytes(data[pos:pos + count], "big")
            pos += count
        need(pos + size <= len(data), "certificate_der_bound")
        yield tag, data[pos:pos + size]
        pos += size


def certificate_host(cert, host, started_ns):
    outer = list(der_nodes(cert))
    need(len(outer) == 1 and outer[0][0] == 0x30, "actual_certificate_sequence")
    signed = list(der_nodes(outer[0][1]))
    need(len(signed) == 3 and signed[0][0] == 0x30 and signed[2][0] == 3, "actual_certificate_signed_shape")
    tbs = list(der_nodes(signed[0][1]))
    validity = list(der_nodes(tbs[4 if tbs[0][0] == 0xa0 else 3][1]))
    need(len(validity) == 2, "actual_certificate_validity")
    times = []
    for tag, value in validity:
        need(tag in (23, 24), "certificate_time_type")
        times.append(datetime.strptime(value.decode("ascii"), "%y%m%d%H%M%SZ" if tag == 23 else "%Y%m%d%H%M%SZ")
                     .replace(tzinfo=timezone.utc).timestamp())
    need(times[0] <= started_ns / 10**9 <= times[1], "actual_certificate_not_expired")
    names = []
    for tag, value in tbs:
        if tag != 0xa3:
            continue
        extensions = list(der_nodes(value))
        need(len(extensions) == 1 and extensions[0][0] == 0x30, "certificate_extensions")
        for _, extension in der_nodes(extensions[0][1]):
            parts = list(der_nodes(extension))
            if parts[0] == (6, b"\x55\x1d\x11"):
                need(parts[-1][0] == 4, "certificate_SAN_type")
                san = list(der_nodes(parts[-1][1]))
                need(len(san) == 1 and san[0][0] == 0x30, "certificate_SAN_sequence")
                names.extend(v.decode("ascii") for k, v in der_nodes(san[0][1]) if k == 0x82)
    need(host in names, "actual_certificate_SAN_host")


def validate_permission(value, direction, named=False):
    expected = expected_permission(direction, named)
    if named and direction == "proxy_to_direct" and "other_group_names" not in value:
        # An absent repeated protobuf field is empty, not an additional group.
        # Scalar permission presence and reverse named AUTO remain mandatory.
        value = dict(value, other_group_names=[])
    need(all(key in value and type(value[key]) is type(want) and value[key] == want
             for key, want in expected.items()), "explicit_direction_permission")
    if not named:
        groups = value.get("other_groups", [])
        need(isinstance(groups, list) and len(groups) == (1 if direction == "direct_to_proxy" else 0),
             "exact_permitted_other_groups")
        if groups:
            need(groups[0]["name"] == "AUTO", "exact_permitted_other_group_name")


def validate_pacing(receipt, evidence, negative=""):
    pauses = receipt.get("application_read_pause_count", 0)
    pause_ns = receipt.get("application_read_pause_ns", 0)
    integer(pauses, "actual_pause_count")
    integer(pause_ns, "actual_pause_duration")
    large = receipt["host"] == "download.example" and receipt["id"] != "held-original"
    if negative == "application_limited" and large:
        need(pauses == 65 and pause_ns >= 65 * 125000 * 1000 and
             pause_ns < evidence["FinishedUnixNS"] - evidence["StartedUnixNS"] and
             pause_ns <= receipt["elapsed_ms"] * 10**6 + 999999, "actual_65_application_reads_not_padding")
    else:
        need(pauses == pause_ns == 0, "no_unreported_other_condition_pacing")


def negative_trials(arm, proof):
    negative = arm["negative_scenario"]
    need(negative in NEGATIVE_CONDITIONS and arm["negative_condition"] == NEGATIVE_CONDITIONS[negative] and
         arm["direction"] == "proxy_to_direct", "actual_original_negative_condition")
    decisions = proof["negative_decisions"]
    labels = ["negative-baselines"]
    for i in range(3):
        labels.extend([f"negative-before-comparison-{i}", f"negative-comparison-{i}"])
    labels.extend(["negative-warm", "after-held"])
    need([d["Label"] for d in decisions] == labels and
         all(type(d["ObservedUnixMS"]) is int and d["ObservedUnixMS"] > 0 for d in decisions) and
         [d["ObservedUnixMS"] for d in decisions] == sorted(d["ObservedUnixMS"] for d in decisions), "nine_actual_negative_decisions")
    nonnil = [d["Trial"] for d in decisions if d["Trial"] is not None]
    trial = proof["original_trial"]
    if nonnil:
        trial_id = validate_original_trial(trial)
        need(all(t == trial for t in nonnil), "negative_same_original_trial_metadata")
    else:
        need(trial == {"IdentitySHA256": "", "BaselineIdentity": "", "CandidateIdentity": "", "IssuedAtUnixMS": 0,
                       "ValidUntilUnixMS": 0, "MaxNewConnections": 0, "MaxConcurrentConnections": 0, "DialTimeoutMS": 0},
             "no_fabricated_unissued_trial")
        trial_id = ""
    resources = index(proof["resources"], "ID", "negative_exact_resources")
    trials = []
    for i in range(3):
        name = f"learning-comparison-{i}"
        resource = resources[name]
        before = next(d for d in decisions if d["Label"] == f"negative-before-comparison-{i}")
        actual = resource["ActualSelection"]
        is_trial = before["Trial"] is not None
        need(actual["ActualAttemptLane"] == ("trial_candidate" if is_trial else "rank_selected") and
             actual["TrialIdentitySHA256"] == (trial_id if is_trial else "") and
             actual["RankBasis"] != "target_transfer_preferred", "negative_actual_decision_resource_join")
        if is_trial:
            trials.append(name)
    need(0 <= len(trials) <= 3 and arm.get("trial_ids", []) == [trial_id] * len(trials) and
         (negative == "application_limited" or len(trials) == 3), "original_negative_trial_count")
    warm = resources["warm"]["ActualSelection"]
    need(warm["RankBasis"] != "target_transfer_preferred" and warm["ActualAttemptLane"] == "rank_selected" and
         warm["TrialIdentitySHA256"] == "", "negative_warm_baseline_no_trial_credit")
    for resource in resources.values():
        receipt = next(c for c in arm["client_receipts"] if c["id"] == resource["ID"])
        validate_pacing(receipt, resource, negative)
        need(resource["ReadPauseCount"] == receipt.get("application_read_pause_count", 0) and
             resource["ReadPauseNS"] == receipt.get("application_read_pause_ns", 0), "negative_resource_actual_pause_join")
    if not nonnil:
        # Local comparison context from actual cold selection, NOT an issued
        # trial or serialized permission. Never emit it as trial evidence.
        trial = dict(trial, BaselineIdentity=resources["cold"]["ActualSelection"]["SelectedCandidateIdentity"])
    return trial, trials


def validate_initial_account_absence(evidence, page, transfer, proof, trial, issued):
    need(evidence["phase"] == "negative-baselines" and
         evidence["before_registry"] == evidence["after_registry"] and
         evidence["before_runtime_config"] == evidence["after_runtime_config"] and
         evidence["before_grants"] == evidence["after_grants"], "initial_read_no_clock_entries_config_grant_write")
    registry = evidence["before_registry"]
    need(re.fullmatch(r"0x[0-9a-f]+", registry["RegistryIdentity"]) and
         type(registry["Clock"]) is int and registry["Clock"] >= 0 and
         registry["TrialIdentitySHA256"] == (trial["IdentitySHA256"] if issued else "") and
         registry["OriginalAccountFound"] is False and
         registry["TrialIdentitySHA256"] not in registry["ScopedEntryIDs"] and
         all(type(registry[k]) is list and registry[k] == sorted(set(registry[k])) for k in ("LegacyEntryIDs", "ScopedEntryIDs")),
         "actual_original_account_not_created")
    grants = evidence["before_grants"]
    for key in ("ProfileID", "ConfigurationRevision", "CollectionRevision", "Slots", "SlotRevisions"):
        need(grants[key] == proof["confirmed_permission"][key], "initial_same_original_confirmed_permission")
    need(all(r["FinishedUnixNS"] // 10**6 > page["snapshot_unix_ms"] or r["ActualSelection"] is None or
             r["ActualSelection"]["ActualAttemptLane"] != "trial_candidate" and r["ActualSelection"]["TrialIdentitySHA256"] == ""
             for r in proof["resources"]), "initial_absence_not_after_real_trial")
    diagnostics = evidence["actual_read_diagnostics"]
    need(type(diagnostics) is list and len(diagnostics) <= 32, "initial_bounded_actual_read_diagnostics")
    if issued:
        need(transfer is not None and transfer.get("current", {}).get("source_current") is True and
             transfer["current"].get("trial") is None and
             any(d["Stage"] == "account_missing_or_mismatch" and d["TrialIdentitySHA256"] == trial["IdentitySHA256"] and
                 all(d[k] is True for k in ("SourceKnown", "SourceCurrent", "AccountChecked", "BudgetLockAcquired")) and
                 d["AccountFound"] is False for d in diagnostics), "initial_actual_account_absence_not_known_zero")
    else:
        need(transfer is None or transfer.get("trial") is None and transfer.get("current", {}).get("trial") is None,
             "initial_unissued_trial_stays_unissued")


def validate_negative_page(label, page, transfer, proof, trial, trials, directory=None):
    decision = next(d for d in proof["negative_decisions"] if d["Label"] == label)
    issued = decision["Trial"] is not None
    initial = label == "negative-baselines"
    if initial:
        need(directory is not None and decision["InitialAccountAbsenceFile"] == "negative-baselines.account-absence.json",
             "initial_actual_account_absence_file_required")
        evidence = json_bytes(raw_file(directory, decision["InitialAccountAbsenceFile"], 2 * 1024 * 1024))
        validate_initial_account_absence(evidence, page, transfer, proof, trial, issued)
    else:
        need(not decision.get("InitialAccountAbsenceFile"), "initial_absence_not_reused_after_trial")
    if transfer is None:
        need(not issued and decision["Comparison"] is None and decision["ComparisonIdentitySHA256"] == "",
             "negative_missing_transfer_only_when_unqualified")
        return
    actual_trial = transfer.get("trial")
    if not issued:
        need(actual_trial is None, "negative_no_public_unissued_trial")
    else:
        need(actual_trial is not None and actual_trial["identity_sha256"] == trial["IdentitySHA256"], "negative_public_original_trial")
        for key, field in (("baseline_identity", "BaselineIdentity"), ("candidate_identity", "CandidateIdentity"),
                           ("issued_at_unix_ms", "IssuedAtUnixMS"), ("valid_until_unix_ms", "ValidUntilUnixMS"),
                           ("max_new_connections", "MaxNewConnections"), ("max_concurrent_connections", "MaxConcurrentConnections"),
                           ("dial_timeout_ms", "DialTimeoutMS")):
            need(actual_trial[key] == trial[field], "negative_public_trial_not_renewed")
        completed = 0 if label == "negative-baselines" else int(label[-1]) + 1 if label.startswith("negative-comparison-") else 3
        used = sum(int(name[-1]) < completed for name in trials)
        if not initial:
            budget = transfer["current"]["trial"]
            need(budget["identity_sha256"] == trial["IdentitySHA256"] and budget["used_connections"] == used and
                 budget["active_connections"] == 0 and budget["remaining_connections"] == 3 - used,
                 "negative_current_registry_no_refill")
    need(transfer.get("comparison_identity_sha256", "") == decision["ComparisonIdentitySHA256"], "negative_actual_comparison_identity")
    comparison = decision["Comparison"]
    if comparison is not None:
        need(comparison["BaselineSamples"] >= 3 and comparison["CandidateSamples"] >= 3 and
             comparison["BaselineUpperBPS"] > 0 and comparison["CandidateLowerBPS"] > 0 and
             comparison["RequestedDestinationRelation"] == "same_requested_destination" and
             comparison["ObservedAtUnixMS"] < comparison["ValidUntilUnixMS"], "negative_qualified_comparison_not_false_preference")
    for adoption in transfer.get("adoptions", []):
        selection = adoption["selection"]
        need(selection["rank_basis"] != "target_transfer_preferred", "negative_public_no_false_adoption")


def original(direction):
    return "AUTO" if direction == "proxy_to_direct" else "DIRECT"


def fast(direction):
    return "DIRECT" if direction == "proxy_to_direct" else "AUTO"


def held_path(name, direction):
    if name == "native_direct":
        return "DIRECT"
    if name == "native_proxy":
        return "AUTO"
    return original(direction)


def validate_receipts(arm, directory):
    name, direction = arm["arm"], arm["direction"]
    negative = arm.get("negative_scenario") or ""
    expected_ids = set(ids_for(name, negative))
    clients = index(arm["client_receipts"], "id", "client_receipts")
    sources = index(arm["server_receipts"], "id", "source_receipts")
    sockets = index(arm["source_socket_receipts"], "ID", "actual_source_sockets")
    need(set(clients) == set(sources) == set(sockets) == expected_ids, "all_planned_resources_no_drop_or_replay")
    need(arm["expected_resource_count"] == len(expected_ids), "original_resource_budget")
    evidence = index(arm["actual_client_evidence"], "ID", "all_actual_client_evidence")
    need(set(evidence) == expected_ids, "all_arms_actual_TLS_and_body_evidence")
    used = set()
    proxies = arm["proxy_socket_receipts"]
    if name == "raw_direct" and proxies is None:
        # Required property is present: the fresh raw arm's nil Go slice
        # means no CONNECT. Other arms require actual proxy-only tuples.
        proxies = []
    need(isinstance(proxies, list) and len(proxies) <= len(expected_ids) + 2, "bounded_connect_receipts")
    need(len({p["ID"] for p in proxies}) == len(proxies), "connect_identity_duplicate")
    for identity, row in clients.items():
        expected = body_for(identity)
        other, held = identity.startswith("other-"), identity == "held-original"
        host = "proxy-only.example" if other else "download.example"
        need(row["host"] == host and row["bytes"] == len(expected) and row["sha256"] == sha(expected),
             "complete_resource_identity")
        integer(row["elapsed_ms"], "actual_elapsed", 1, 95000 if held else 24000)
        need(all(row[k] == sources[identity][k] for k in ("id", "host", "path", "origin", "bytes", "sha256")),
             "client_origin_full_body_join")
        actual = sockets[identity]
        need(actual["Host"] == host and actual["Path"] == row["path"] and
             actual["ObservedLocal"] == row["origin"] == "198.51.100.10:443" and
             0 < actual["StartedUnixNS"] <= actual["FinishedUnixNS"], "actual_origin_socket_join")
        peer = socket(actual["ObservedPeer"])[0]
        if row["path"] == "DIRECT":
            need(peer not in ("198.51.100.20", "198.51.100.21"), "direct_no_proxy_peer")
        else:
            need(row["path"] == "AUTO" and peer in ("198.51.100.20", "198.51.100.21"), "actual_proxy_peer")
            candidates = [(i, p) for i, p in enumerate(proxies) if i not in used and
                          p["UpstreamLocal"] == actual["ObservedPeer"] and
                          p["UpstreamRemote"] == actual["ObservedLocal"] and
                          p["ObservedUnixNS"] <= actual["StartedUnixNS"] and
                          p["Authority"] in (host + ":443", "198.51.100.10:443")]
            need(len(candidates) == 1, "unique_connect_origin_tuple")
            used.add(candidates[0][0])
            socket(candidates[0][1]["ClientLocal"])
            socket(candidates[0][1]["ClientRemote"])
        # Mandatory raw files for EVERY arm. Missing baseline bodies/certs
        # cannot be replaced by a receipt hash or a default-arm's body.
        body = raw_file(directory, identity + ".actual-client-body", 2 * 1024 * 1024)
        need(body == expected, "raw_actual_client_body")
        validate_resource_metadata(evidence[identity], row, directory, arm["actual_process"])
        need(evidence[identity]["VerifiedChainCount"] == 1 and evidence[identity]["TLSHandshakeComplete"] is True,
             "actual_TLS_verified_complete_not_summary_only")
        validate_pacing(row, evidence[identity], negative)
        want = "AUTO" if other else held_path(name, direction) if held else None
        if want is None:
            if name == "raw_direct" or name == "native_direct":
                want = "DIRECT"
            elif name == "native_proxy":
                want = "AUTO"
            elif name == "default_netpilot" and negative and identity.startswith("learning-comparison-"):
                resource = next(r for r in arm["current_scoped_authority"]["resources"] if r["ID"] == identity)
                want = "DIRECT" if resource["ActualSelection"]["ActualAttemptLane"] == "trial_candidate" else "AUTO"
            elif name == "default_netpilot" and not negative and (identity.startswith("learning-trial-") or identity == "warm"):
                want = fast(direction)
            else:
                want = original(direction)
        need(row["path"] == want, "original_trial_warm_proxy_only_path")
    health = [p for i, p in enumerate(proxies) if i not in used]
    need(all(p["Authority"] == "198.51.100.20:8080" for p in health) and len(health) <= 2,
         "no_unaccounted_business_or_probe")
    need(arm["cold"] == clients["cold"] and arm["warm"] == clients["warm"], "cold_warm_original_receipts")
    need(arm.get("learning_excluding_cold", []) == [clients[i] for i in main_ids(negative)[1:-1]] if name == "default_netpilot"
         else arm.get("learning_excluding_cold", []) == [], "learning_budget")
    need(arm.get("proxy_only_controls", []) == ([clients["other-cold"], clients["other-warm"]] if name != "raw_direct" else []),
         "proxy_only_controls")
    return clients


def projection(protocol, name, decoded, protojson=True):
    if not name.startswith("netpilot."):
        name = "netpilot.v1." + name
    fields = {f["name"]: f for f in protocol.messages[name].values()}
    result = {}
    def scalar(f, value):
        t = f["type"]
        if t == 11:
            return projection(protocol, f["target"], value, protojson)
        if t == 12:
            return base64.b64encode(value).decode()
        if protojson and t == 14:
            return protocol.enums[f["target"]][value]
        if protojson and t in (3, 4, 6, 16, 18):
            return str(value)
        return value
    for key, value in decoded.items():
        f = fields[key]
        if f["label"] == 3:
            if value:
                result[key] = [scalar(f, v) for v in value]
        elif f["type"] == 11:
            result[key] = scalar(f, value)
        elif f["optional"] or f["oneof"] is not None or value not in ("", b"", 0, False):
            result[key] = scalar(f, value)
    return result


def operation_files(directory, proof, protocol, negative=""):
    operations = proof["public_operations"]
    labels = ["rule-preview", "rule-confirm"] + list(NEGATIVE_PAGE_LABELS if negative else PAGE_LABELS)
    need([o["Label"] for o in operations] == labels, "exact_typed_public_operation_order")
    result = {}
    for op in operations:
        label = op["Label"]
        qraw = raw_file(directory, op["RequestFile"], 1024 * 1024)
        araw = raw_file(directory, op["ResponseFile"], 1024 * 1024)
        need(op["RequestFile"] == label + ".request.pb" and op["ResponseFile"] == label + ".response.pb" and
             sha(qraw) == op["RequestSHA256"] and sha(araw) == op["ResponseSHA256"], "raw_wire_file_hash")
        q, a = protocol.decode("RequestEnvelope", qraw), protocol.decode("ResponseEnvelope", araw)
        need(q["protocol_version"] == a["protocol_version"] == 1 and
             q["schema_fingerprint"] == a["schema_fingerprint"] == protocol.fingerprint and
             q["request_id"] == a["request_id"] == "scoped-e4e-" + label and
             "error" not in a, "typed_wire_envelope_correlation")
        need(json_bytes(raw_file(directory, label + ".request.json")) == projection(protocol, "RequestEnvelope", q) and
             json_bytes(raw_file(directory, label + ".response.json")) == projection(protocol, "ResponseEnvelope", a),
             "wire_json_projection_not_labels")
        operation = "preview_enhancement_grant" if label == "rule-preview" else "confirm_enhancement_grant" if label == "rule-confirm" else "read_runtime_enhancement_target_cache"
        need(set(q["execute"]) == set(a["execute"]) == {operation}, "exact_public_opcode")
        result[label] = (q, a["execute"][operation])
        if label == "rule-confirm":
            payload = protocol.canonical_mutation("ConfirmEnhancementGrantRequest", q["execute"][operation])
            canonical = raw_file(directory, op["CanonicalMutationPayloadFile"], 65536)
            need(op["CanonicalMutationPayloadFile"] == label + ".canonical-mutation-payload.json" and
                 canonical == go_json(payload, sort=True) and sha(canonical) == op["CanonicalMutationPayloadSHA256"],
                 "actual_canonical_mutation_payload")
            ref, receipt = q["mutation_ref"], a["execute"][operation]["mutation"]
            need(ref == receipt["ref"] and ref["operation"] == protocol.operation_number(operation) and
                 receipt["state"] == 3 and ref["payload_fingerprint"] == "sha256:" + sha(canonical),
                 "durable_mutation_exact_ref_fingerprint")
            parts = ref["logical_id"].split(":")
            need(len(parts) == 4 and parts[0] == "m1" and parts[1:3] == [str(ref["created_unix_ms"]), str(ref["expires_unix_ms"])] and
                 re.fullmatch(r"[0-9a-f]{32}", parts[3]) and
                 ref["created_unix_ms"] <= receipt["terminal_unix_ms"] < ref["expires_unix_ms"], "durable_mutation_horizon")
        else:
            need("mutation_ref" not in q and not op["CanonicalMutationPayloadFile"] and not op["CanonicalMutationPayloadSHA256"],
                 "readonly_preview_page_not_mutation")
    return result


def scope_equal(actual, expected):
    need(actual["kind"] == "rule" and set(actual) == {"kind", "rule"}, "not_global_or_other_scope")
    need(actual["rule"] == expected, "record_original_rule_scope_join")


def validate_original_trial(trial):
    need(trial["MaxNewConnections"] == 3 and trial["MaxConcurrentConnections"] == 1 and trial["DialTimeoutMS"] == 1000,
         "finite_original_trial_budget")
    need(isinstance(trial["IdentitySHA256"], str) and re.fullmatch(r"sha256:[0-9a-f]{64}", trial["IdentitySHA256"]),
         "original_trial_identity")
    need(0 < trial["IssuedAtUnixMS"] < trial["ValidUntilUnixMS"], "original_trial_deadline")
    return trial["IdentitySHA256"]


def validate_scoped(arm, directory, protocol, clients):
    proof = arm["current_scoped_authority"]
    need(isinstance(proof, dict) and "L2" in proof["evidence_scope"] and not arm.get("native_core_events"),
         "current_scoped_not_implicit_legacy")
    unauthorized, granted, final = proof["unauthorized_before"], proof["confirmed_permission"], proof["permission_after"]
    need(unauthorized["Slots"] == [] and len(granted["Slots"]) == len(final["Slots"]) == 1,
         "no_implicit_scope_before_explicit_grant")
    need(granted["Slots"] == final["Slots"], "confirmed_permission_not_renewed_or_replaced")
    slot, record = granted["Slots"][0], granted["Slots"][0]["record"]
    need(slot["state"] == "active" and record["schema_version"] == 1 and record["origin"] == "explicit_review_confirm" and
         record["source"]["profile_id"] == granted["ProfileID"], "actual_current_confirmed_record")
    direction = arm["direction"]
    validate_permission(record["permissions"], direction)
    negative = arm.get("negative_scenario") or ""
    ops = operation_files(directory, proof, protocol, negative)
    preview, review = ops["rule-preview"][0]["execute"]["preview_enhancement_grant"], ops["rule-preview"][1]["review"]
    confirm, committed = ops["rule-confirm"][0]["execute"]["confirm_enhancement_grant"], ops["rule-confirm"][1]["result"]
    need(set(preview) == {"profile_id", "expected_state_version", "expected_configuration_revision",
                          "catalog_identity_sha256", "permissions", "rule"} and
         preview["rule"] == {"binding_ordinal": 0}, "actual_explicit_rule_preview_not_pool")
    validate_permission(preview["permissions"], direction, named=True)
    validate_permission(review["permissions"], direction)
    expected_rule = review["scope"]["rule"]
    need(set(review["scope"]) == {"rule"} and expected_rule["kind"] == "Domain" and expected_rule["value"] == "download.example" and
         expected_rule.get("binding_ordinal", 0) == 0 and expected_rule["original_adapter"] == original(direction),
         "actual_download_rule_not_proxy_only_or_match")
    # Go model emits binding_ordinal=0 whereas protobuf ordinary zero omits it.
    expected_rule = dict(expected_rule, binding_ordinal=0)
    scope_equal(record["scope"], expected_rule)
    need(preview["profile_id"] == review["profile_id"] == committed["profile_id"] == granted["ProfileID"] and
         preview["expected_configuration_revision"] == review["configuration_revision"] == record["source"]["configuration_revision"],
         "record_profile_configuration_join")
    need(confirm == {"profile_id": review["profile_id"], "review_id": review["review_id"], "review_sha256": review["review_sha256"],
                     "expected_collection_revision": review["collection_revision"], "expected_slot_revision": review["slot_revision"]},
         "confirm_review_exact_CAS")
    need(committed["record_id"] == record["id"] and committed["record_sha256"] == record["identity_sha256"] and
         committed["revision"] == record["revision"] and committed["desired_state"] == "active" and
         review["scope_sha256"] == slot["scope_sha256"] and record["review_sha256"] == review["review_sha256"],
         "confirmed_record_scope_hash_join")
    need(committed["slot_revision"] == granted["SlotRevisions"][slot["scope_sha256"]] == final["SlotRevisions"][slot["scope_sha256"]] and
         granted["CollectionRevision"] == final["CollectionRevision"] and
         unauthorized["ProfileID"] == granted["ProfileID"] == final["ProfileID"], "actual_slot_collection_CAS_not_renewed")
    validate_import(arm, directory, record)
    captures = proof["source_captures"]
    need(isinstance(captures, list) and 1 <= len(captures) <= 64, "actual_source_capture_bound")
    for capture in captures:
        need(capture["ProfileID"] == granted["ProfileID"] and
             capture["ConfigurationRevision"] == review["configuration_revision"] and
             capture["CatalogIdentitySHA256"] == preview["catalog_identity_sha256"] and
             capture["ProfileContentSHA256"] == record["source"]["content_sha256"] and
             capture["Publication"]["ArtifactSHA256"] == "sha256:" + arm["engine_yaml_sha256"] and
             0 < capture["IssuedAtUnixMS"] < capture["ValidUntilUnixMS"] <= capture["IssuedAtUnixMS"] + 30000,
             "current_source_capture_binding")
    need(all(c["Publication"] == captures[0]["Publication"] for c in captures), "same_source_recapture_not_new_authority")
    if negative:
        trial, trials = negative_trials(arm, proof)
        trial_id = trial["IdentitySHA256"]
    else:
        trial = proof["original_trial"]
        trial_id = validate_original_trial(trial)
        need(arm["trial_ids"] == [trial_id] * 3, "no_trial_reissue_or_extra_trial")
    rows = proof["private_native_core_outcomes"]
    need(isinstance(rows, list) and 1 <= len(rows) <= 4096, "bounded_actual_native_core_outcomes")
    resources = index(proof["resources"], "ID", "actual_resource_metadata")
    need(set(resources) == set(clients), "all_actual_resources_metadata")
    used, attempts = set(), set()
    for identity, resource in resources.items():
        validate_resource_metadata(resource, clients[identity], directory, arm["actual_process"])
        begin, end = resource["TraceStart"], resource["TraceEnd"]
        need(type(begin) is int and type(end) is int and 0 <= begin <= end <= len(rows), "exact_resource_trace_range")
        scoped = identity in main_ids(negative)
        need(resource["Scoped"] is scoped, "ungranted_held_and_proxy_only_no_scope")
        if not scoped:
            need(begin == end and resource["AttemptID"] == resource["ActualCoreFlowIdentity"] == resource["ActualNativeFlowIdentity"] == "" and
                 resource["ActualSelection"] is None, "ungranted_resource_no_private_learning")
            continue
        need(begin < end and not used.intersection(range(begin, end)), "opaque_trace_not_borrowed")
        used.update(range(begin, end))
        closed = [r for r in rows[begin:end] if r["kind"] == "transport_closed"]
        observed = [r["observed_unix_ns"] for r in rows[begin:end] if r["actual_core_flow_admitted"] is True]
        need(observed == sorted(observed), "original_flow_observation_time_order")
        need(len(closed) == 1, "one_original_terminal")
        terminal = closed[0]
        attempt = terminal["attempt_id"]
        need(attempt not in attempts, "new_occurrence_not_replayed")
        attempts.add(attempt)
        core, native = terminal["actual_core_flow_identity"], terminal["actual_native_flow_identity"]
        need(re.fullmatch(r"0x[0-9a-f]+", core) and re.fullmatch(r"0x[0-9a-f]+", native), "opaque_admitted_flow_observed")
        need(resource["AttemptID"] == attempt and resource["ActualCoreFlowIdentity"] == core and resource["ActualNativeFlowIdentity"] == native and
             resource["ActualSelection"] == terminal["selection"], "resource_original_opaque_terminal_join")
        for row in rows[begin:end]:
            validate_trace(row, terminal, record, review, preview, captures, resource, direction, identity, trial, committed["slot_revision"], negative)
            if row.get("actual_core_flow_identity") is not None:
                need(row["actual_core_flow_identity"] == core and row["actual_native_flow_identity"] == native, "original_opaque_flow_not_replaced")
        need(terminal["actual_terminal_settled"] is True and terminal["actual_core_flow_admitted"] is True and
             terminal["actual_native_flow_retained"] is True and terminal["download_bytes"] >= len(BODY),
             "exact_durable_original_terminal_not_boolean_only")
    need(used == set(range(len(rows))), "no_unaccounted_private_learning")
    for label in NEGATIVE_PAGE_LABELS if negative else PAGE_LABELS:
        page = ops[label][1]
        request = ops[label][0]["execute"]["read_runtime_enhancement_target_cache"]["first"]
        target = {"kind": "domain", "value": "download.example", "port": 443, "protocol": "tcp", "family": "any"}
        need(request["profile_id"] == granted["ProfileID"] and request["target"] == target and
             page["profile_id"] == granted["ProfileID"] and page["selected_target"] == target and
             page["complete"] is True and page["total_entries"] == len(page["entries"]) == 1,
             "public_page_exact_current_target")
        need(proof["public_pages"][label] == projection(protocol, "ReadRuntimeEnhancementTargetCacheResponse", page, False),
             "public_page_raw_wire_not_rendered_flag")
        entry = page["entries"][0]
        need(entry["record_id"] == record["id"] and entry["target"] == target and
             entry["source"]["original_adapter"] == original(direction), "public_page_actual_record_source")
        transfer = entry.get("transfer") if negative else entry["transfer"]
        if negative:
            validate_negative_page(label, page, transfer, proof, trial, trials, directory)
            continue
        need(transfer["trial"]["identity_sha256"] == trial_id, "public_original_trial_no_refill")
        for pb_key, go_key in (("baseline_identity", "BaselineIdentity"), ("candidate_identity", "CandidateIdentity"),
                               ("issued_at_unix_ms", "IssuedAtUnixMS"), ("valid_until_unix_ms", "ValidUntilUnixMS"),
                               ("max_new_connections", "MaxNewConnections"), ("max_concurrent_connections", "MaxConcurrentConnections"),
                               ("dial_timeout_ms", "DialTimeoutMS")):
            need(transfer["trial"][pb_key] == proof["original_trial"][go_key], "public_immutable_trial_metadata")
        current = transfer["current"]
        need(all(current.get(k) is True for k in ("source_current", "permission_current", "receipt_custody_current")), "public_current_facets_known")
        if label.startswith("trial-complete-") or label in ("comparison-ready", "warm-adopted", "after-held"):
            used = int(label[-1]) + 1 if label.startswith("trial-complete-") else 3
            budget = current["trial"]
            need(budget["identity_sha256"] == trial_id and budget["used_connections"] == used and
                 budget["active_connections"] == 0 and budget["remaining_connections"] == 3 - used and budget["retired"] is False,
                 "actual_registry_trial_no_credit_refill")
        if label == "comparison-ready":
            need(transfer["state"] == "comparison_ready" and transfer.get("comparison_identity_sha256") and
                 len(transfer["paths"]) == 2, "full_original_comparison_cohort")
            paths = {p["candidate_identity"]: p for p in transfer["paths"]}
            for candidate, trial_count in ((proof["original_trial"]["BaselineIdentity"], 0), (proof["original_trial"]["CandidateIdentity"], 3)):
                path = paths[candidate]
                need(path["sample_count"] == 3 and path.get("trial_sample_count", 0) == trial_count and path["consistent_identity"] is True,
                     "actual_three_baselines_and_three_trial_samples")
                need(path["lower_bytes_per_second"] > 0 and path["upper_bytes_per_second"] >= path["lower_bytes_per_second"], "actual_transfer_rates")
        if label in ("warm-adopted", "after-held"):
            need(transfer.get("comparison_identity_sha256"), "warm_comparison_not_missing")
            warm = resources["warm"]
            adoptions = [a for a in transfer["adoptions"] if a["attempt_id"] == warm["AttemptID"] and a["stage"] == "transport_closed"]
            need(len(adoptions) == 1 and adoptions[0]["candidate_identity"] == proof["original_trial"]["CandidateIdentity"] and
                 adoptions[0]["selection"]["actual_attempt_lane"] == "rank_selected" and
                 adoptions[0]["selection"]["rank_basis"] == "target_transfer_preferred" and
                 not adoptions[0]["selection"].get("trial_identity_sha256"), "actual_warm_adoption_no_trial")


def validate_resource_metadata(resource, receipt, directory, process):
    identity, expected = resource["ID"], body_for(resource["ID"])
    need(resource["Host"] == receipt["host"] and resource["BodyBytes"] == receipt["bytes"] == len(expected) and
         resource["BodySHA256"] == receipt["sha256"] == sha(expected) and
         resource["BodyFile"] == identity + ".actual-client-body" and raw_file(directory, resource["BodyFile"], 2 * 1024 * 1024) == expected,
         "raw_resource_body_metadata_join")
    cert = raw_file(directory, resource["PeerCertificateFile"], 65536)
    need(resource["PeerCertificateFile"] == identity + ".peer-certificate.der" and
         resource["PeerCertificateSHA256"] == sha(cert) and resource["VerifiedServerName"] == resource["Host"] and
         resource["ActualTLSVersion"] in (0x0303, 0x0304),
         "actual_verified_peer_certificate")
    start, end, deadline = resource["StartedUnixNS"], resource["FinishedUnixNS"], resource["RequestDeadlineUnixNS"]
    need(process["started_unix_ns"] <= start <= end <= process["finished_unix_ns"] and
         deadline - start == (240 if identity == "held-original" else 24) * 10**9 and end <= deadline,
         "actual_resource_frozen_deadline")
    need(type(receipt["elapsed_ms"]) is int and receipt["elapsed_ms"] == (end - start) // 1000000,
         "reported_elapsed_bound_to_actual_completion")
    certificate_host(cert, resource["Host"], start)
    need(resource["HTTPStatus"] == 200 and resource["HTTPContentLength"] == len(expected) and resource["ResponseEOF"] is True,
         "actual_HTTP_complete_body")
    # net.Pipe application endpoints are not source socket observations.
    need(resource["ApplicationLocal"] and resource["ApplicationRemote"], "actual_application_connection_metadata")


def validate_flow_window(row, resource):
    if row["actual_core_flow_admitted"] is True:
        start, observed = row["started_unix_ns"], row["observed_unix_ns"]
        need(type(start) is int and type(observed) is int and
             resource["StartedUnixNS"] <= start <= observed <= resource["FinishedUnixNS"],
             "original_flow_within_actual_resource_window")


def validate_prebusiness_trace(row):
    need(row["kind"] in ("adapter_return", "target_tcp_connected") and
         (row["kind"] != "target_tcp_connected" or row["adapter_chain"] == ["DIRECT"]) and
         row["started_unix_ns"] == row["observed_unix_ns"] == 0 and row["requested_address"] == "" and
         row["download_bytes"] == row["upload_bytes"] == 0 and row["actual_native_flow_retained"] is False,
         "original_prebusiness_return_not_fabricated_flow")


def native_selection_projection(value, actual_candidate):
    keys = {"RankBasis", "RankSelectedCandidateIdentity", "SelectedCandidateIdentity", "ActualAttemptLane",
            "ComparisonIdentitySHA256", "TrialIdentitySHA256"}
    need(isinstance(value, dict) and set(value) == keys and
         value["SelectedCandidateIdentity"] == actual_candidate, "native_actual_selected_candidate")
    # Match the production scopedEnhancementSelectionFacts conversion exactly:
    # Core names the ranked candidate; Native also retains the actual trial.
    return {"RankBasis": value["RankBasis"], "SelectedCandidateIdentity": value["RankSelectedCandidateIdentity"],
            "ActualAttemptLane": value["ActualAttemptLane"], "ComparisonIdentitySHA256": value["ComparisonIdentitySHA256"],
            "TrialIdentitySHA256": value["TrialIdentitySHA256"]}


def validate_trace(row, terminal, record, review, preview, captures, resource, direction, identity, trial, slot_revision, negative=""):
    validate_flow_window(row, resource)
    need(row["attempt_id"] == terminal["attempt_id"] and row["candidate_identity"] == terminal["candidate_identity"] and
         row["adapter_chain"] == terminal["adapter_chain"],
         "original_attempt_candidate_chain_join")
    flow = row["actual_core_flow_admitted"] is True
    if flow:
        need(row["started_unix_ns"] == terminal["started_unix_ns"] and row["requested_address"] == "198.51.100.10" and
             row["actual_native_flow_retained"] is True, "original_flow_time_destination")
    else:
        validate_prebusiness_trace(row)
    need(row["accepted"] == 1 and type(row["ingest_tries"]) is int and row["ingest_tries"] >= 1, "actual_original_ingest_not_nilerror_ACK")
    binding = row["lease_binding"]
    need(binding["RecordID"] == record["id"] and binding["RecordSHA256"] == record["identity_sha256"] and
         binding["RecordRevision"] == record["revision"] and binding["ScopeSHA256"] == review["scope_sha256"] and
         binding["SlotRevision"] == slot_revision and
         binding["ProfileID"] == record["source"]["profile_id"] and
         binding["ConfigurationRevision"] == record["source"]["configuration_revision"] and
         binding["CatalogIdentitySHA256"] == preview["catalog_identity_sha256"], "private_record_scope_source_join")
    scope_equal(binding["Scope"], record["scope"]["rule"])
    validate_permission(binding["Permissions"], direction)
    need(any(binding["CaptureID"] == c["CaptureID"] and binding["CatalogCaptureID"] == c["CatalogCaptureID"] and
             binding["Publication"] == c["Publication"] and binding["IssuedAtUnixMS"] == c["IssuedAtUnixMS"] and
             binding["ValidUntilUnixMS"] <= c["ValidUntilUnixMS"] for c in captures), "actual_capture_lease_publication")
    if flow:
        need(binding["IssuedAtUnixMS"] <= row["started_unix_ns"] // 10**6 < binding["ValidUntilUnixMS"], "original_allocation_within_capture")
    need(row["binding_ordinal"] == resource["ActualRuleIndex"] == 0 and resource["ActualRuleIndexKnown"] is True and
         row["rule_fingerprint"] == resource["RuleFingerprint"] == record["scope"]["rule"]["rule_fingerprint"],
         "actual_admission_time_original_rule")
    need(row["target"]["identity"] == {"kind": "domain", "value": "download.example", "port": 443, "protocol": "tcp", "family": "any"},
         "no_cross_target_scope")
    selection = row["selection"]
    is_trial = selection["ActualAttemptLane"] == "trial_candidate" if negative else identity.startswith("learning-trial-")
    candidate = trial["CandidateIdentity"] if is_trial or identity == "warm" and not negative else trial["BaselineIdentity"]
    ranked = trial["BaselineIdentity"] if is_trial else candidate
    need(row["candidate_identity"] == candidate and selection["SelectedCandidateIdentity"] == ranked, "ranked_vs_actual_trial_candidate")
    need(selection["ActualAttemptLane"] == ("trial_candidate" if is_trial else "rank_selected") and
         selection["TrialIdentitySHA256"] == (trial["IdentitySHA256"] if is_trial else ""), "exact_finite_trial_lane")
    need(row["adapter_chain"] == (["DIRECT"] if (is_trial or identity == "warm" and not negative) == (direction == "proxy_to_direct") else ["test-node", "AUTO"]),
         "actual_original_chain_direction")
    if negative:
        need(selection["RankBasis"] != "target_transfer_preferred" and
             (identity.startswith("learning-comparison-") or not is_trial) and
             (identity != "warm" or selection["TrialIdentitySHA256"] == ""), "negative_no_false_preference_or_warm_trial")
    if row.get("actual_original_admission"):
        opened = row["actual_original_admission"]
        need(opened["attempt_id"] == row["attempt_id"] and opened["candidate_identity"] == row["candidate_identity"] and
             opened["started_unix_ns"] == row["started_unix_ns"] and
             native_selection_projection(opened["selection"], row["candidate_identity"]) == selection and
             opened["adapter_chain"] == row["adapter_chain"] and opened["requested_address"] == row["requested_address"],
             "opaque_opened_original_not_reattached")
    if row["kind"] == "transport_closed":
        need(row.get("actual_original_admission") is not None and row["windows"] and
             row["upload_bytes"] > 0 and row["download_bytes"] >= len(BODY), "original_terminal_bytes_windows")


def validate_import(arm, directory, record):
    policy, request, receipt = arm["default_policy"], arm["default_policy_import_request"], arm["default_policy_import"]
    raw = raw_file(directory, "original.yaml", 65536)
    content = "sha256:" + sha(raw)
    need(request == {"source_name": "e4e-independent.yaml", "content_descriptor": {"content_size_bytes": len(raw), "content_sha256": content},
                     "initial_routing_policy": {"built_in": {"expected_profile_content_sha256": content,
                                                            "ref": {"id": "smart-balanced-v1", "version": 2}}}}, "staged_atomic_original_default_import")
    need(policy["mode"] == "built_in" and policy["built_in"] == {"id": "smart-balanced-v1", "version": 2} and
         policy["dynamic_rules_enabled"] is True and policy["profile_id"] == record["source"]["profile_id"] and
         policy["resolved_profile_content_sha256"] == record["source"]["content_sha256"] == content and
         policy["runtime_policy"]["strategy"] == "balanced" and policy["compatibility"] == "applicable", "actual_imported_default_v2")
    payload = go_json(request, sort=True)
    need(receipt["operation"] == "save_profile" and receipt["state"] == "committed" and receipt["terminal"] is True and
         not receipt.get("replayed") and not receipt.get("durability_uncertain") and
         receipt["payload_sha256"] == sha(payload) and receipt["fingerprint"] == "sha256:" + sha(payload), "actual_default_import_journal_payload")
    need(receipt["created_unix_ms"] <= receipt["completed_unix_ms"] < receipt["expires_unix_ms"], "actual_default_import_horizon")


def validate_cost(arm):
    for key in ("user_us", "system_us", "max_rss_kib", "open_fds", "loopback_receive_bytes", "loopback_transmit_bytes"):
        left, right = integer(arm["cost_before"][key], "measured_cost"), integer(arm["cost_after"][key], "measured_cost")
        if key in ("user_us", "system_us", "loopback_receive_bytes", "loopback_transmit_bytes"):
            need(right >= left, "cost_counter_rollback")
    need(arm["cost_after"]["max_rss_kib"] > 0, "actual_maxrss")


def build_settings(rows):
    need(isinstance(rows, list), "actual_build_settings")
    result = {}
    for row in rows:
        need(isinstance(row, dict) and set(row) <= {"Key", "Value"} and
             isinstance(row.get("Key"), str) and row["Key"] and row["Key"] not in result and
             isinstance(row.get("Value", ""), str), "unique_actual_build_setting")
        # Go omits empty struct string fields. This is an observed empty
        # value, not permission to infer required race/tag settings.
        result[row["Key"]] = row.get("Value", "")
    return result


def source_files(repo):
    paths = {repo / "go.mod", repo / "go.sum"}
    for directory in SOURCE_DIRS:
        for path in (repo / directory).rglob("*"):
            if "__pycache__" in path.parts or path.suffix in (".pyc", ".pyo"):
                continue
            need(not path.is_symlink(), "frozen_source_symlink")
            if path.is_file():
                paths.add(path)
    return [{"path": p.relative_to(repo).as_posix(), "sha256": sha(p.read_bytes())} for p in sorted(paths)]


def validate_preflight(run, repo, manifest):
    p = read_json(run / "source-preflight.json")
    before, after = read_json(run.parent / "source-before.json"), read_json(run.parent / "source-after.json")
    exits = read_json(run.parent / "actual-exits.json")
    negative = manifest.get("negative_scenario") or ""
    need((p.get("negative_scenario") or "") == (exits.get("negative_scenario") or "") == negative,
         "actual_runner_negative_scenario_join")
    need(p["contract_sha256"] == manifest["contract_sha256"] and
         Path(p["contract_path"]).resolve() == (repo / "scripts" / contract_tuple(manifest["direction"], negative)[0]).resolve() and
         p["planned_blocks"] == manifest["planned_samples_per_arm_phase"] and p["minimum_valid_samples_per_arm_phase"] == 20,
         "runner_original_contract_and_sample_join")
    need(p["kind"] == "scoped-e4e-actual-runner-v1" and p["schema_version"] == 1 and
         p["go_version"] == "go1.25.5" and p["goos"] == "linux" and p["race_enabled"] is True and
         p["compile_excluded"] is True and p["mode"] == manifest["mode"] and p["direction"] == manifest["direction"] and
         p["run_id"] == manifest["run_id"] and p["compile_exit"] == p["run_exit"] == exits["compile"] == exits["run"] == 0,
         "actual_runner_compile_and_run")
    need(before == after == p["source_files"] == source_files(repo) and
         p["source_before_sha256"] == p["source_after_sha256"] == sha(go_json(before, sort=True)) and
         exits["source_equal"] is True and exits["binary_equal"] is True, "whole_source_frozen_current")
    binary = Path(p["test_binary"])
    need(binary.resolve().parent == run.resolve().parent and binary.is_file() and not binary.is_symlink() and
         binary.stat().st_size <= MAX_FILE and sha(binary.read_bytes()) == p["binary_sha256"] == p["binary_after_sha256"],
         "actual_binary_before_after")
    need(p["compile_finished_unix_ns"] <= p["run_started_unix_ns"] < p["run_finished_unix_ns"] and
         p["run_finished_unix_ns"] - p["run_started_unix_ns"] <= 50 * 60 * 10**9,
         "compile_excluded_original_whole_run_budget")
    test_name = "TestE4EIndependentNegativeNativeArms" if negative else "TestE4EIndependentNativeArms"
    need(p["compile_argv"][1:] == ["test", "-race", "-c", "-tags", "netpilot_transfer_lab", "-o", str(binary), "./mobile/mihomo"] and
         p["run_argv"] == [str(binary), "-test.run=^" + test_name + "$", "-test.v", "-test.timeout=52m"],
         "actual_command_all_original_arms")
    started = read_json(run.parent / "workload-started.json")
    need(type(p["actual_parent_pid"]) is int and p["actual_parent_pid"] > 0 and
         p["actual_parent_pid"] == manifest["actual_parent_pid"] == started["actual_parent_pid"] and
         started["argv"] == p["run_argv"] and
         p["run_started_unix_ns"] <= started["observed_unix_ns"] <= p["run_finished_unix_ns"] and
         started["accepted_full_batch"] is False, "actual_started_parent_process_join")
    identity = read_json(run / "binary-identity.json")
    settings = build_settings(identity["build_info"]["Settings"])
    need(identity["test_binary_sha256"] == p["binary_sha256"] and identity["build_info"]["GoVersion"] == "go1.25.5" and
         settings.get("-race") == "true" and settings.get("-tags") == "netpilot_transfer_lab", "actual_race_binary_build_identity")
    need(p["android_accepted"] is False and p["whole_goal_complete"] is False and p["accepted_full_batch"] is False,
         "runner_never_awards_acceptance")
    return p


def validate_process(arm, child, preflight):
    p = arm["actual_process"]
    need(type(p["actual_pid"]) is int and type(child["actual_pid"]) is int and p["actual_pid"] > 0 and
         p["actual_pid"] != preflight["actual_parent_pid"] and
         p["actual_pid"] == child["actual_pid"] and child["exit_code"] == 0 and child["run_id"] == arm["run_id"] and
         re.fullmatch(r"net:\[\d+\]", p["network_namespace"]) and p["network_namespace"] != preflight["parent_namespace"] and
         p["interfaces"] == [{"name": "lo", "addresses": ADDRESSES}], "actual_independent_namespace_pid")
    script = "ip link set lo up\n" + "".join("ip addr add " + ip + "/32 dev lo\n" for ip in
                                           ("198.51.100.10", "198.51.100.11", "198.51.100.20", "198.51.100.21", "198.51.100.53")) + 'exec "$@"'
    test_name = "TestE4EIndependentNegativeNativeArms" if arm.get("negative_scenario") else "TestE4EIndependentNativeArms"
    expected_argv = ["unshare", "-Urn", "sh", "-eu", "-c", script, "netpilot-e4e-independent", preflight["test_binary"],
                     "-test.run=^" + test_name + "$", "-test.v"]
    need(preflight["run_started_unix_ns"] <= child["started_unix_ns"] <= p["started_unix_ns"] <= p["finished_unix_ns"] <=
         child["finished_unix_ns"] <= preflight["run_finished_unix_ns"] and
         child["finished_unix_ns"] - child["started_unix_ns"] <= 95 * 10**9 and child["argv"] == expected_argv,
         "actual_child_serial_lifetime")
    return p


def validate_baseline(arm):
    need(not arm.get("current_scoped_authority") and not arm.get("native_core_events") and
         not arm.get("default_policy") and not arm.get("trial_ids"), "native_baseline_no_scope_or_learning")
    for key in ("baseline_profiles_before", "baseline_profiles_after"):
        profiles = arm[key]
        need(profiles["profiles"] == [] and not profiles.get("active_profile_id"), "actual_baseline_zero_profile_catalog")
    need(arm["baseline_grant_catalog_empty"] is True, "baseline_catalog_observation")


def gains_and_calibration(arms, spec, blocks):
    by = {(a["block"], a["arm"]): a for a in arms}
    direction = arms[0]["direction"]
    for block in range(1, blocks + 1):
        quick = by[block, "native_proxy" if direction == "direct_to_proxy" else "raw_direct"]["cold"]["elapsed_ms"]
        slow = by[block, "raw_direct" if direction == "direct_to_proxy" else "original_yaml"]["cold"]["elapsed_ms"]
        need(quick * 100 < slow * 75, "every_independent_block_calibration_25_percent")
    medians = {name: {phase: statistics.median(by[b, name][phase]["elapsed_ms"] for b in range(1, blocks + 1))
                      for phase in ("cold", "warm")} for name in spec["arms"]}
    gains = {}
    for name in ("original_yaml", "native_fallback"):
        before, warm = medians[name]["warm"], medians["default_netpilot"]["warm"]
        gain = 100 * (before - warm) / before
        need(gain >= 25, "both_original_independent_controls_25_percent_gain")
        gains[name] = gain
    return medians, gains


def negative_medians(arms, spec, blocks):
    by = {(a["block"], a["arm"]): a for a in arms}
    need(len(by) == blocks * 5 and spec["arms"] == list(ARMS), "negative_full_independent_denominator")
    medians = {name: {phase: statistics.median(by[b, name][phase]["elapsed_ms"] for b in range(1, blocks + 1))
                      for phase in ("cold", "warm")} for name in ARMS}
    deviations = {}
    for name in ARMS:
        for phase in ("cold", "warm"):
            reference = medians["raw_direct"][phase]
            value = 100 * abs(medians[name][phase] - reference) / reference
            need(value <= spec["maximum_matched_median_deviation_percent"], "negative_equal_condition_10_percent")
            deviations[name + ":" + phase] = value
    regressions = {}
    for name in ("original_yaml", "native_fallback"):
        value = 100 * (medians["default_netpilot"]["warm"] - medians[name]["warm"]) / medians[name]["warm"]
        need(value <= spec["maximum_warm_regression_percent"], "negative_warm_regression_10_percent")
        regressions[name] = value
    return medians, {"matched_deviation_percent": deviations, "warm_regression_percent": regressions}


def verify(run, repo=REPO, audit_smoke=False):
    result = {"accepted_full_batch": False, "android_accepted": False, "whole_goal_complete": False,
              "full_e4e_accepted": False, "scope": "L2_current_scoped_independent_controlled_batch_only",
              "errors": [], "validated_arms": 0}
    def checked(label, call):
        try:
            return call()
        except (Rejected, OSError, KeyError, ValueError, TypeError, IndexError, OverflowError):
            result["errors"].append(label + ":required_proof_rejected")
            return None
    manifest = checked("manifest", lambda: read_json(run / "manifest.json"))
    if manifest is None:
        return result
    direction, mode = manifest["direction"], manifest["mode"]
    negative = manifest.get("negative_scenario") or ""
    need(direction in CONTRACTS and mode in ("full", "smoke") and re.fullmatch(r"[0-9a-f]{16}", manifest["run_id"]),
         "one_actual_frozen_run_identity")
    raw = raw_file(run, "frozen-contract.json")
    spec = validate_contract(raw, direction, negative)
    need(raw == (repo / "scripts" / contract_tuple(direction, negative)[0]).read_bytes() and manifest["contract_sha256"] == sha(raw),
         "current_and_emitted_original_contract")
    blocks = 20 if mode == "full" else 1
    need(manifest["planned_samples_per_arm_phase"] == blocks and manifest["seed"] == spec["seed"] and
         len(manifest["order"]) == blocks and all(sorted(seq) == sorted(spec["arms"]) for seq in manifest["order"]),
         "all_original_planned_arms_blocks")
    summary = read_json(run / "summary.json")
    need(summary["mode"] == mode and summary["direction"] == direction and summary["test_failed"] is False and
         (summary.get("negative_scenario") or "") == negative and
         not summary.get("failed_arm") and summary["completed_arms"] == len(summary["results"]) == blocks * len(spec["arms"]) and
         summary["full_e4e_accepted"] is False and summary["android_accepted"] is False, "all_failures_retained_no_partial_acceptance")
    preflight = checked("preflight", lambda: validate_preflight(run, repo, manifest))
    protocol = Protocol((repo / "contracts/netpilot/v1/schema.pb").read_bytes())
    all_arms, previous_end = [], 0
    scheduled_index = 0
    for block, sequence in enumerate(manifest["order"], 1):
        for name in sequence:
            label = f"block-{block:02d}-{name}"
            entry = summary["results"][scheduled_index]
            scheduled_index += 1
            def arm_check():
                nonlocal previous_end
                directory = run / label
                arm = read_json(directory / "result.json")
                need(arm == entry and arm["arm"] == name and arm["block"] == block and arm["direction"] == direction and
                     arm["run_id"] == manifest["run_id"] and arm["passed"] is True and (arm.get("negative_scenario") or "") == negative and
                     (not negative or arm["negative_condition"] == NEGATIVE_CONDITIONS[negative]),
                     "raw_child_summary_original_identity")
                need(preflight is not None, "preflight_required_for_every_arm")
                child = read_json(directory / "child-process.json")
                process = validate_process(arm, child, preflight)
                need(child["started_unix_ns"] >= previous_end, "no_parallel_arms_or_calibration_traffic")
                previous_end = child["finished_unix_ns"]
                yaml = raw_file(directory, "original.yaml", 65536)
                expected = ORIGINAL_YAML.replace("DOMAIN,download.example,AUTO", "DOMAIN,download.example,DIRECT") if direction == "direct_to_proxy" else ORIGINAL_YAML
                need(yaml == expected.encode() and sha(yaml) == arm["original_yaml_sha256"], "original_yaml_not_rewritten_business_rule")
                if name == "raw_direct":
                    need(arm["engine_yaml_sha256"] == "not_applicable", "raw_no_native_engine")
                else:
                    need(sha(raw_file(directory, "engine.yaml", 2 * 1024 * 1024)) == arm["engine_yaml_sha256"], "actual_engine_artifact_hash")
                validate_cost(arm)
                clients = validate_receipts(arm, directory)
                if name == "default_netpilot":
                    validate_scoped(arm, directory, protocol, clients)
                else:
                    validate_baseline(arm)
                if name == "native_fallback":
                    need(set(arm["fallback_health_ms"]) == {"DIRECT", "test-node"}, "both_native_candidates_usable")
                all_arms.append(arm)
                return True
            if checked(label, arm_check):
                result["validated_arms"] += 1
    if len(all_arms) == blocks * len(spec["arms"]):
        metrics = checked("negative_equivalence" if negative else "gain_calibration",
                          lambda: negative_medians(all_arms, spec, blocks) if negative else gains_and_calibration(all_arms, spec, blocks))
        if metrics:
            result["medians"] = metrics[0]
            result["negative_metrics" if negative else "warm_reduction_percent"] = metrics[1]
    result["accepted_full_batch"] = mode == "full" and not audit_smoke and not result["errors"] and result["validated_arms"] == 20 * len(spec["arms"])
    result["smoke"] = mode == "smoke"
    if negative:
        result["scope"] = "L2_current_scoped_independent_negative_condition_only"
        result["negative_scenario"] = negative
        result["accepted_negative_batch"] = result["accepted_full_batch"]
    return result


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("run_dir", type=Path)
    parser.add_argument("--repo", type=Path, default=REPO)
    parser.add_argument("--audit-smoke", action="store_true")
    args = parser.parse_args()
    try:
        result = verify(args.run_dir, args.repo, args.audit_smoke)
    except (Rejected, OSError, ValueError, KeyError, TypeError, IndexError, OverflowError):
        result = {"accepted_full_batch": False, "android_accepted": False, "whole_goal_complete": False,
                  "full_e4e_accepted": False, "errors": ["required_proof_rejected"]}
    print(json.dumps(result, sort_keys=True))
    return 0 if result["accepted_full_batch"] else 1


if __name__ == "__main__":
    raise SystemExit(main())
