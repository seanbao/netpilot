#!/usr/bin/env python3
"""Independently verify a frozen, completed native negative-transfer experiment."""
import argparse
import hashlib
import json
from pathlib import Path
import statistics


CONDITIONS = {
    "equal_paths": {"source_chunk_delay_us": 62500, "client_chunk_delay_us": 0, "require_three_trials": True},
    "origin_limited": {"source_chunk_delay_us": 125000, "client_chunk_delay_us": 0, "require_three_trials": True},
    "application_limited": {"source_chunk_delay_us": 0, "client_chunk_delay_us": 125000, "require_three_trials": False},
}
ARMS = ["raw_direct", "original_yaml", "native_fallback", "default_netpilot", "native_direct"]


def require(condition, message):
    if not condition:
        raise ValueError(message)


def sha(data):
    return hashlib.sha256(data).hexdigest()


def read(path):
    return json.loads(path.read_text())


def verify(base, preflight):
    state, summary, manifest = [read(base / name) for name in ("runner-state.json", "summary.json", "manifest.json")]
    require(state["state"] == "passed" and state["exit_code"] == 0, "experiment did not pass")
    require(not state["source_changes_before"] and not state["source_changes_after"] and state["binary_unchanged"], "inputs changed")
    raw_contract = (base / "frozen-contract.json").read_bytes()
    contract = json.loads(raw_contract)
    require(sha(raw_contract) == summary["contract_sha256"] == manifest["contract_sha256"] == state["contract_sha256"] == preflight["contract_sha256"], "contract identity differs")
    require(contract["schema_version"] == 3 and contract["seed"] == manifest["seed"] == 20260927, "wrong schema/seed")
    require(contract["negative_scenarios"] == CONDITIONS and contract["arms"] == ARMS, "conditions changed")
    require(contract["paired_blocks"] == contract["minimum_valid_samples_per_arm_phase"] == 20, "sample budget changed")
    require((contract["request_deadline_seconds"], contract["arm_deadline_seconds"], contract["run_deadline_minutes"]) == (24, 95, 50), "deadlines changed")
    require(contract["maximum_matched_median_deviation_percent"] == contract["maximum_warm_regression_percent"] == 10, "threshold changed")
    require(contract["default_policy_version"] == 2 and contract["default_policy_provisioning"] == "staged_profile_import_initial_policy", "wrong policy provisioning")
    scenario = summary["negative_scenario"]
    require(scenario in CONDITIONS and scenario == manifest["negative_scenario"] == state["negative_scenario"], "scenario mismatch")
    condition = CONDITIONS[scenario]
    require(summary["direction"] == manifest["direction"] == state["direction"] == "proxy_to_direct", "negative direction differs")
    mode = summary["mode"]
    require(mode in ("smoke", "full") and mode == state["mode"] == manifest["mode"], "mode differs")
    blocks = 20 if mode == "full" else 1
    require(summary["negative_batch_accepted"] == (mode == "full"), "smoke promoted to acceptance")
    require(not any(summary[x] for x in ("first_batch_accepted", "full_e4e_accepted", "android_accepted", "test_failed")), "invalid broad acceptance")
    require(manifest["planned_samples_per_arm_phase"] == blocks and manifest["minimum_for_first_batch_acceptance"] == 20, "wrong sample count")
    results = summary["results"]
    require(summary["completed_arms"] == len(results) == blocks * len(ARMS), "missing or extra arms")
    require(len(manifest["order"]) == blocks and all(sorted(order) == sorted(ARMS) for order in manifest["order"]), "invalid arm order")
    require([(r["block"], r["arm"]) for r in results] == [(i + 1, arm) for i, order in enumerate(manifest["order"]) for arm in order], "results not in planned order")
    body = b"actual measured download content\n" * 32768
    require(len(body) == contract["body_bytes"] and sha(body) == contract["body_sha256"], "resource changed")
    pairs = business_bytes = proxy_only = held = trial_count = pauses = 0
    policies = set()
    for r in results:
        arm, block = r["arm"], r["block"]
        directory = base / f"block-{block:02d}-{arm}"
        require(read(directory / "result.json") == r and r["passed"], "arm receipt differs from summary")
        require(r["direction"] == "proxy_to_direct" and r["negative_scenario"] == scenario and r["negative_condition"] == condition, "arm condition differs")
        original = (directory / "original.yaml").read_bytes()
        require(sha(original) == r["original_yaml_sha256"], "original YAML identity differs")
        require(b"DOMAIN,download.example,AUTO" in original and b"DOMAIN,proxy-only.example,AUTO" in original, "original routes changed")
        expected_count = 2 if arm == "raw_direct" else 10 if arm == "default_netpilot" else 5
        require(r["expected_resource_count"] == expected_count, "resource budget changed")
        if arm == "raw_direct":
            require(r["engine_yaml_sha256"] == "not_applicable", "raw arm used an engine")
        else:
            require(sha((directory / "engine.yaml").read_bytes()) == r["engine_yaml_sha256"] and r["held_connection_preserved"], "engine or held connection differs")
        clients, servers = r["client_receipts"], r["server_receipts"]
        client, server = [{x["id"]: x for x in rows} for rows in (clients, servers)]
        require(len(client) == len(server) == len(clients) == len(servers) == expected_count and client.keys() == server.keys(), "duplicate/missing receipt or replay")
        require(client["cold"] == r["cold"] and client["warm"] == r["warm"], "phase receipt differs")
        expected_ids = {"cold", "warm"}
        if arm != "raw_direct":
            expected_ids |= {"held-original", "other-cold", "other-warm"}
        if arm == "default_netpilot":
            expected_ids |= {"learning-baseline-1", "learning-baseline-2", *(f"learning-comparison-{i}" for i in range(3))}
        require(client.keys() == expected_ids, "unexpected resource identities")
        original_path = "DIRECT" if arm in ("raw_direct", "native_direct") else "AUTO"
        require(r["cold"]["path"] == r["warm"]["path"] == original_path, "false warm preference")
        for identity, received in client.items():
            sent = server[identity]
            require(all(received[k] == sent[k] for k in ("id", "host", "path", "origin", "bytes", "sha256")), "client/source join failed")
            require(received["origin"] == "198.51.100.10:443", "origin changed")
            large = identity not in ("held-original", "other-cold", "other-warm")
            if identity == "held-original":
                expected = b"held original connection content"
                held += 1
                require(received["path"] == original_path and received["host"] == "download.example", "held path changed")
            elif identity in ("other-cold", "other-warm"):
                expected = b"proxy-only target content"
                proxy_only += 1
                require(received["path"] == "AUTO" and received["host"] == "proxy-only.example", "unrelated target changed")
            else:
                expected = body
                business_bytes += received["bytes"]
                require(received["host"] == "download.example" and 0 < received["elapsed_ms"] <= 24000, "resource scope/deadline invalid")
            require(received["bytes"] == len(expected) and received["sha256"] == sha(expected), "incomplete or corrupt body")
            pause_count, pause_ns = received.get("application_read_pause_count", 0), received.get("application_read_pause_ns", 0)
            if large and scenario == "application_limited":
                require(pause_count == 65 and 65 * 125000000 <= pause_ns < (received["elapsed_ms"] + 1) * 1000000, "application did not consume bytes under frozen pacing")
            else:
                require(pause_count == pause_ns == 0, "unexpected application pacing")
            if large and condition["source_chunk_delay_us"]:
                require(sent["elapsed_ms"] + 1 >= 65 * condition["source_chunk_delay_us"] / 1000, "source pacing was not observed")
            pauses += pause_count
        pairs += len(client)
        if arm == "default_netpilot":
            policy = r["default_policy"]
            require(policy["mode"] == "built_in" and policy["built_in"] == {"id": "smart-balanced-v1", "version": 2}, "custom/stale policy")
            require(policy["resolved_profile_content_sha256"] == "sha256:" + sha(original) and policy["compatibility"] == "applicable" and policy["migration_state"] == "adopted", "policy source differs")
            require(policy["dynamic_rules_enabled"] and policy["runtime_policy"]["enabled"] and r["policy_unchanged"], "policy disabled or changed")
            policies.add(policy["policy_sha256"])
            request, imported = r["default_policy_import_request"], r["default_policy_import"]
            require(request == {"source_name": "e4e-independent.yaml", "content_descriptor": {"content_size_bytes": len(original), "content_sha256": policy["resolved_profile_content_sha256"]}, "initial_routing_policy": {"built_in": {"expected_profile_content_sha256": policy["resolved_profile_content_sha256"], "ref": policy["built_in"]}}}, "default was not atomically imported")
            require(imported["operation"] == "save_profile" and imported["state"] == "committed" and imported["terminal"] and not imported.get("replayed") and not imported.get("durability_uncertain"), "import was not committed")
            require(imported["result"]["profile_id"] == policy["profile_id"] and imported["payload_sha256"] == sha(json.dumps(request, sort_keys=True, separators=(",", ":")).encode()), "import payload differs")
            trials = r.get("trial_ids", [])
            require(len(trials) <= 3 and (not trials or len(set(trials)) == 1 and trials[0].startswith("sha256:")), "trial budget reopened")
            require(not condition["require_three_trials"] or len(trials) == 3, "required actual comparisons missing")
            if trials:
                require(r["trial_candidate"]["type"] == "direct", "unexpected trial candidate")
            trial_count += len(trials)
            learning = r["learning_excluding_cold"]
            require([x["id"] for x in learning] == ["learning-baseline-1", "learning-baseline-2", *(f"learning-comparison-{i}" for i in range(3))], "learning resources differ")
            require(all(client[x["id"]] == x for x in learning) and all(x["path"] == "AUTO" for x in learning[:2]), "baseline or learning receipt changed")
            final = r["negative_final_plan"]
            require(final["plan"]["primary"].get("name") == "AUTO" and final["plan"]["reason_code"] != "target_transfer_preferred", "false preference")
            # A published plan can retain the same exhausted finite allowance;
            # native admission, rather than deleting that declaration, enforces
            # its cap. It must not acquire a new identity or more credits.
            if final.get("transfer_trial"):
                retained = final["transfer_trial"]
                require(len(trials) == 3 and retained["identity_sha256"] == trials[0] and retained["max_new_connections"] == 3 and retained["max_concurrent_connections"] == 1, "trial reopened after comparison")
            events = r["native_core_events"]
            # The held request is opened first and completes last; all other
            # requests are serial and have exactly one native settled event.
            require(len(events) == len(clients) == len({e["attempt_id"] for e in events}), "native attempt missing or replayed")
            require(clients[-1]["id"] == "held-original", "held stream did not complete last")
            ordered = [clients[-1], *clients[:-1]]
            observed_trials = []
            for received, event in zip(ordered, events):
                require(event["host"] == received["host"] and event["stage"] == "settled" and event["disposition"] == "winner" and event["original_adapter"] == "AUTO", "native request association differs")
                require(event["candidate_adapter"] == received["path"] and event["actual_adapter"] == ("DIRECT" if received["path"] == "DIRECT" else "test-node"), "native and source path differ")
                trial = event.get("transfer_trial_identity_sha256")
                if trial:
                    require(received["id"].startswith("learning-comparison-") and received["path"] == "DIRECT", "trial used by warm/control request")
                    observed_trials.append(trial)
                else:
                    require(received["path"] == "AUTO", "uncredited direct request")
            require(observed_trials == trials, "trial receipts differ")
        elif arm == "native_fallback":
            require(set(r["fallback_health_ms"]) == {"DIRECT", "test-node"}, "fallback candidates not healthy")
            engine = (directory / "engine.yaml").read_text()
            require("type: fallback" in engine and "proxies: [test-node, DIRECT]" in engine and "DOMAIN,download.example,AUTO" in engine, "fallback control changed")
        require("PASS" in (directory / "child.log").read_text(), "child did not pass")
    medians = {arm: {f"{phase}_ms": statistics.median(r[phase]["elapsed_ms"] for r in results if r["arm"] == arm) for phase in ("cold", "warm")} for arm in ARMS}
    require(medians == summary["medians"], "reported medians differ")
    for phase in ("cold_ms", "warm_ms"):
        reference = medians["raw_direct"][phase]
        require(all(100 * abs(medians[arm][phase] - reference) / reference <= 10 for arm in ARMS), "non-equivalent path condition")
    regressions = {arm: 100 * (medians["default_netpilot"]["warm_ms"] - medians[arm]["warm_ms"]) / medians[arm]["warm_ms"] for arm in ("original_yaml", "native_fallback")}
    require(all(value <= 10 for value in regressions.values()), "default regressed")
    require((pairs, proxy_only, held) == (blocks * 27, blocks * 8, blocks * 4), "total resource accounting differs")
    binary = read(base / "binary-identity.json")
    require(binary["build_info"]["GoVersion"] == preflight["go_env"]["GOVERSION"] and binary["test_binary_sha256"] == state["binary_sha256"] == preflight["binary_sha256"], "compiled binary differs")
    require(state["source_sha256"] == preflight["source_sha256"], "frozen source differs")
    return {"passed": True, "mode": mode, "negative_scenario": scenario, "accepted_controlled_batch": mode == "full", "paired_blocks": blocks, "independent_arms": len(results), "exact_client_source_receipt_pairs": pairs, "proxy_only_complete_resources": proxy_only, "held_original_connections_preserved": held, "complete_large_resource_bytes": business_bytes, "actual_candidate_trials": trial_count, "application_read_pauses": pauses, "policy_hashes": sorted(policies), "medians": medians, "warm_regression_percent": regressions, "test_binary_sha256": binary["test_binary_sha256"], "contract_sha256": sha(raw_contract), "limits": "Controlled Linux native sockets only; smoke is non-accepting. Not Android, public network, full E4e/J6b, or whole Goal acceptance."}


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("report", type=Path)
    parser.add_argument("--preflight", type=Path, required=True)
    args = parser.parse_args()
    result = verify(args.report, read(args.preflight))
    with (args.report / "receipt-audit.json").open("x") as output:
        json.dump(result, output, indent=2, sort_keys=True)
        output.write("\n")
    print(json.dumps(result, indent=2, sort_keys=True))
