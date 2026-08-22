#!/usr/bin/env python3
"""Prepare and exchange the existing Android fair20 driver's owned files.

No build, install, network alteration, test dispatch, outcome rewriting or
acceptance award. The caller coordinates the selected device and peer process.
"""
from __future__ import annotations

import argparse
import base64
import ipaddress
import json
import os
from pathlib import Path
import re
import shlex
import ssl
import subprocess
import time
from urllib.parse import urlsplit

import verify_scoped_authority_fair20_report as V

ROOT = Path(__file__).resolve().parents[2]
PHYSICAL = {
    "schema_version": 1, "kind": "android-scoped-fair20-physical-v1",
    "transport": "ordinary_unbound_application_system_VPN",
    "positive_target_scope": "controlled_nonlocal_IPv4",
    "arm_isolation": "fresh_Profile_and_TUN_same_Android_process",
    "baseline_authority": "Core_policy_disabled_zero_grants",
    "selector_persistence": "disabled_in_owned_yaml",
    "control_socket_join": "independent_proxy_connection_ID_and_origin_sockets",
    "native_fallback_health": "owned_peer_raw_receipts_before_business",
    "endpoint_custody": "public_DNS_target_TLS_leaf_and_frozen_origin_socket",
    "dns_mode": "redir_host_actual_nonlocal_A_record",
    "request_deadline_ms": 15000, "arm_deadline_ms": 180000,
    "cleanup_deadline_ms": 5000, "paired_blocks": 20,
}
PHYSICAL_V2 = dict(PHYSICAL, schema_version=2, kind="android-scoped-fair20-physical-v2", tls_identity_evidence=True)
ENCODE = lambda value: base64.b64encode(value).decode("ascii")


def bounded_file(path, maximum=4*1024*1024):
    path = Path(path)
    V.need(path.is_file() and not path.is_symlink() and 0 < path.stat().st_size <= maximum, "bounded_regular_file")
    return path.read_bytes()


def write_new(path, body):
    path = Path(path)
    V.need(not path.exists() and not path.is_symlink(), "fresh_output_required")
    path.parent.mkdir(parents=True, exist_ok=True, mode=0o700)
    with path.open("xb") as output:
        os.chmod(path, 0o600)
        output.write(body)
        output.flush()
        os.fsync(output.fileno())


def public_ipv4(value):
    V.need(isinstance(value, str) and re.fullmatch(r"(?:0|[1-9][0-9]{0,2})(?:\.(?:0|[1-9][0-9]{0,2})){3}", value), "literal_IPv4")
    try:
        address = ipaddress.IPv4Address(value)
    except ipaddress.AddressValueError as error:
        raise V.Rejected("literal_IPv4") from error
    forbidden = ("0.0.0.0/8", "10.0.0.0/8", "100.64.0.0/10", "127.0.0.0/8", "169.254.0.0/16",
                 "172.16.0.0/12", "192.0.0.0/24", "192.0.2.0/24", "192.88.99.0/24", "192.168.0.0/16",
                 "198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24", "224.0.0.0/3")
    V.need(not any(address in ipaddress.IPv4Network(network) for network in forbidden), "positive_target_must_be_nonlocal_IPv4")
    return str(address)


def endpoint(raw):
    V.need(isinstance(raw, str), "IPv4_endpoint")
    host, separator, port = raw.rpartition(":")
    V.need(separator == ":" and port.isdecimal(), "IPv4_endpoint")
    try:
        address = ipaddress.IPv4Address(host)
    except ipaddress.AddressValueError as error:
        raise V.Rejected("IPv4_endpoint") from error
    V.need(str(address) == host and not (address.is_unspecified or address.is_multicast or address.is_loopback) and 1 <= int(port) <= 65535, "concrete_control_endpoint")
    return host, int(port)


def planned(global_run, mode="full"):
    V.need(mode in ("smoke", "full"), "matrix_mode")
    result = []
    for scenario, block, order, cells in V.schedule(global_run):
        if mode == "smoke" and block != 1:
            continue
        pair = V.sha(f"{global_run}/{scenario}/{block}")[:16]
        result.append({"scenario": scenario, "block": block, "pair_id": pair,
                       "arm_order": order, "cells": [cell for arm in order for cell in cells[arm]]})
    return result


def arm_id(global_run, pair, arm):
    V.need(arm in V.ARMS, "matrix_arm")
    return V.sha(f"{global_run}/{pair}/{arm}")[:16]


def validate_selection_diagnostics(mode, enabled=False):
    V.need(type(enabled) is bool, "explicit_selection_diagnostics_boolean")
    V.need(mode in ("smoke", "full"), "matrix_mode")
    V.need(not enabled or mode == "smoke", "selection_diagnostics_smoke_only")
    return enabled


def instrumentation_argv(adb, serial, global_run, mode, input_sha256, *, selection_diagnostics=False):
    enabled = validate_selection_diagnostics(mode, selection_diagnostics)
    argv = [str(adb), "-s", serial, "shell", "am", "instrument", "-w", "-r", "-e", "class",
            "app.netpilot.android.AndroidScopedAuthorityFair20InstrumentedTest#physicalThreeArmColdWarmMatrixUsesExplicitCurrentAuthority",
            "-e", "netpilotScopedFair20", "true", "-e", "netpilotScopedFair20Run", global_run,
            "-e", "netpilotScopedFair20Mode", mode, "-e", "netpilotScopedFair20Fixture", f"fair20/{global_run}/batch.json",
            "-e", "netpilotScopedFair20FixtureSha256", input_sha256]
    if enabled:
        argv += ["-e", "netpilotScopedFair20SelectionCapture", "true"]
    return argv + ["app.netpilot.android.test/androidx.test.runner.AndroidJUnitRunner"]


def expected_yaml(manifest, fallback=False, *, tls_identity_evidence=False, tls_override_destination=False):
    """Independent byte oracle for the frozen Kotlin generated fixture only."""
    V.need(type(tls_identity_evidence) is bool, "explicit_TLS_identity_boolean")
    V.need(type(tls_override_destination) is bool and (not tls_override_destination or tls_identity_evidence),
           "explicit_TLS_destination_override")
    proxy_host, proxy_port = endpoint(manifest["proxy_address"])
    dns_host, dns_port = endpoint(manifest["dns_address"])
    ca = "".join("      "+line+"\n" for line in manifest["ca_pem"].rstrip().splitlines())
    sniffer = ""
    if tls_identity_evidence:
        ports = set()
        V.need(isinstance(manifest.get("targets"), list) and manifest["targets"], "frozen_TLS_https_ports")
        for target in manifest["targets"]:
            try:
                url = urlsplit(target["url"])
                V.need(url.scheme == "https" and url.hostname and url.port is not None and 1 <= url.port <= 65535, "frozen_TLS_https_ports")
                ports.add(url.port)
            except (ValueError, TypeError) as error:
                raise V.Rejected("frozen_TLS_https_ports") from error
        encoded_ports = ", ".join(f"'{port}'" for port in sorted(ports))
        override = str(tls_override_destination).lower()
        sniffer = ("sniffer:\n  enable: true\n  force-dns-mapping: true\n  parse-pure-ip: false\n"
                   f"  override-destination: {override}\n  sniff:\n    TLS:\n"
                   f"      ports: [{encoded_ports}]\n      override-destination: {override}\n")
    result = ("mode: rule\nlog-level: info\nipv6: false\nallow-lan: false\nprofile:\n  store-selected: false\n"
              "mixed-port: 0\nport: 0\nsocks-port: 0\nredir-port: 0\ntproxy-port: 0\ngeo-auto-update: false\n"
              "ntp:\n  enable: false\niptables:\n  enable: false\ntls:\n  custom-certifactes:\n    - |\n"+ca+
              "dns:\n  enable: true\n  ipv6: false\n  enhanced-mode: redir-host\n"
              f"  nameserver: [udp://{dns_host}:{dns_port}]\n  default-nameserver: [{dns_host}]\n"+sniffer+
              f"proxies:\n  - {{name: controlled-proxy, type: http, server: {proxy_host}, port: {proxy_port}}}\n"
              "proxy-groups:\n  - name: Review\n    type: "+("fallback" if fallback else "select")+
              "\n    proxies: [controlled-proxy, DIRECT]\n")
    if fallback:
        result += f"    url: '{manifest['native_health_url']}'\n    interval: 3600\n    lazy: false\n"
    return (result+"rules:\n  - MATCH,Review\n").encode()


def validate_peer(entry, pair):
    """The real peer manifest remains byte-identical; no hostname substitution."""
    V.need(entry["pair_id"] == pair["pair_id"] and entry["scenario"] == pair["scenario"] and entry["block"] == pair["block"], "peer_exact_schedule_pair")
    manifest_raw = V.b64(entry["manifest_base64"], 256*1024)
    V.need(V.sha(manifest_raw) == entry["manifest_sha256"], "original_manifest_bytes_hash")
    manifest = V.json_bytes(manifest_raw)
    V.need(manifest["schema_version"] in (1, 2) and manifest["run_id"] == pair["pair_id"], "actual_peer_pair_id")
    public_ipv4(entry["direct_ipv4"])
    origin = ipaddress.IPv4Address(entry["origin_ipv4"])
    V.need(str(origin) == entry["origin_ipv4"] and not (origin.is_unspecified or origin.is_multicast), "frozen_origin_listener_IPv4")
    endpoint(manifest["proxy_address"]); endpoint(manifest["dns_address"])
    V.need(V.pem_sha(manifest["ca_pem"]) == entry["ca_sha256"] and re.fullmatch(r"[0-9a-f]{64}", entry["tls_leaf_sha256"]), "peer_frozen_CA_leaf_hashes")
    try:
        ssl.SSLContext(ssl.PROTOCOL_TLS_CLIENT).load_verify_locations(cadata=manifest["ca_pem"])
    except (ssl.SSLError, ValueError) as error:
        raise V.Rejected("peer_CA_X509_parse") from error
    targets = manifest["targets"]
    V.need(len(targets) == 10 and len({(t["scope"], t["name"]) for t in targets}) == 10, "peer_exact_target_set")
    by_role = {}
    for scope in ("business", "calibration"):
        for name in ("alpha", "beta", "gamma", "delta", "health"):
            matches = [t for t in targets if t["scope"] == scope and t["name"] == name]
            V.need(len(matches) == 1, "peer_exact_target_role")
            target = matches[0]; url = urlsplit(target["url"])
            V.need(url.scheme == "https" and url.hostname == f"{name}.{scope}.{pair['pair_id']}.targetlab.test" and
                   url.port and 1 <= url.port <= 65535 and not (url.path or url.query or url.fragment or url.username or url.password), "peer_frozen_authority")
            V.need(target["condition"] == ("direct_only" if name == "alpha" else "proxy_only" if name == "beta" else "both"), "peer_original_conditions")
            by_role[scope, name] = target
    V.need(manifest["native_health_url"] == by_role["business", "health"]["url"] + "/v1/health", "native_health_exact_authority")
    return manifest


P10_DOWNLOAD_SCENES = {
    "proxy_slow_direct_fast_v1": ("proxy_slow_direct_fast", 62500, 125000),
    "direct_slow_proxy_fast_v1": ("direct_slow_proxy_fast", 125000, 62500),
    "origin_limited_v1": ("origin_limited", 125000, 125000),
    "early_progress_budget_v1": ("early_progress_budget", 62500, 125000),
}
P10_DOWNLOAD_CASES = {
    # This budget/UI case has one actual trial, not the old three-trial comparison.
    # After pause, ordinary Rank may select either authorized member; join the
    # exact source/Native chain before resolving CONNECT count6 versus7.
    "early_progress": {"scene": "early_progress_budget_v1", "members": ["controlled-proxy", "DIRECT"], "original": "controlled-proxy", "candidate": "DIRECT", "within_group": True, "direct_to_proxy": False, "proxy_to_direct": True, "expected_trials": 1, "issued_trial_max_new_connections": 3, "expected_resource_count": 8, "expected_CONNECT_min": 6, "expected_CONNECT_max": 7, "post_budget": "controlled-proxy", "post_pause_members": ["controlled-proxy", "DIRECT"]},
    "positive": {"scene": "proxy_slow_direct_fast_v1", "members": ["controlled-proxy", "DIRECT"], "original": "controlled-proxy", "candidate": "DIRECT", "warm": "DIRECT", "within_group": True, "direct_to_proxy": False, "proxy_to_direct": True, "expected_CONNECT": 6, "expected_trials": 3},
    "reverse": {"scene": "direct_slow_proxy_fast_v1", "members": ["DIRECT", "controlled-proxy"], "original": "DIRECT", "candidate": "controlled-proxy", "warm": "controlled-proxy", "within_group": True, "direct_to_proxy": True, "proxy_to_direct": False, "expected_CONNECT": 6, "expected_trials": 3},
    "origin_limited": {"scene": "origin_limited_v1", "members": ["controlled-proxy", "DIRECT"], "original": "controlled-proxy", "candidate": "DIRECT", "warm": "controlled-proxy", "within_group": True, "direct_to_proxy": False, "proxy_to_direct": True, "expected_CONNECT": 7, "expected_trials": 3},
    "group_no_direct": {"scene": "proxy_slow_direct_fast_v1", "members": ["controlled-proxy"], "original": "controlled-proxy", "candidate": None, "warm": "controlled-proxy", "within_group": True, "direct_to_proxy": False, "proxy_to_direct": False, "expected_CONNECT": 10, "expected_trials": 0},
    "ungranted_direct": {"scene": "proxy_slow_direct_fast_v1", "members": ["controlled-proxy", "DIRECT"], "original": "controlled-proxy", "candidate": None, "warm": "controlled-proxy", "within_group": True, "direct_to_proxy": False, "proxy_to_direct": False, "expected_CONNECT": 10, "expected_trials": 0},
}


def scoped_download_case(case_mode="positive"):
    V.need(type(case_mode) is str and case_mode in P10_DOWNLOAD_CASES, "P10_closed_case_mode")
    return {key: list(value) if isinstance(value, list) else value for key, value in P10_DOWNLOAD_CASES[case_mode].items()}


def _validate_early_progress_download_manifest(manifest):
    """Only the new opt-in case requires the complete frozen drip fixture."""
    V.need(type(manifest.get("run_id")) is str and re.fullmatch(r"[0-9a-f]{16}", manifest["run_id"]),
           "P10_early_exact_run")
    targets = manifest.get("download_targets")
    V.need(type(targets) is list and len(targets) == 4 and all(
        type(item) is dict and item.get("scope") in ("business", "calibration") and
        item.get("name") in ("download", "download-proxy-only") for item in targets), "P10_early_four_targets")
    V.need(len({(item["scope"], item["name"]) for item in targets}) == 4, "P10_early_four_targets")
    pacing = {"chunk_bytes": 16384, "stall_after_bytes": 0, "max_stall_ms": 0,
              "direct_chunk_delay_us": 62500, "proxy_chunk_delay_us": 125000}
    held = {"held_path_prefix": "/v1/download-held/", "held_body_bytes": 32,
            "held_body_sha256": "769fd15537f11bab308580b082d760babaef2a61ad19984e5f55f2847de71461",
            "held_max_wait_ms": 90000}
    for item in targets:
        main = item["name"] == "download"
        V.need(item.get("scenario") == "early_progress_budget_v1" and
               item.get("condition") == ("early_progress_budget" if main else "proxy_only") and
               all(type(item.get(key)) is int and item[key] == value for key, value in pacing.items()),
               "P10_early_frozen_scene_pacing")
        V.need(type(item.get("body_bytes")) is int and item["body_bytes"] == (1081344 if main else 25) and
               item.get("body_sha256") == ("a6e806e7b04f7d732128fb6ada106a98e149f92fada3c89c089b36942bc6c962" if main else
                                           "394d641c3757a831e8836a2c77df4639e5d0bedad67cf1bff4ed5cbc4795999d"),
               "P10_early_frozen_body")
        try:
            url = urlsplit(item.get("url"))
            V.need(url.scheme == "https" and url.hostname ==
                   f"{item['name']}.{item['scope']}.{manifest['run_id']}.targetlab.test" and
                   url.port is not None and 1 <= url.port <= 65535 and
                   not (url.path or url.query or url.fragment or url.username or url.password), "P10_early_exact_authority")
        except (ValueError, TypeError) as error:
            raise V.Rejected("P10_early_exact_authority") from error
        if main and item["scope"] == "business":
            V.need(all(type(item.get(key)) is type(value) and item[key] == value for key, value in held.items()),
                   "P10_early_original_held_contract")
        else:
            V.need(not any(key in item for key in held), "P10_early_no_other_held_control")


def expected_scoped_download_yaml(manifest, case_mode="positive"):
    """P10-only explicit dial-destination override; other fixtures retain false."""
    case = scoped_download_case(case_mode)
    if case_mode == "early_progress":
        _validate_early_progress_download_manifest(manifest)
    V.need("download_scenario" not in manifest and case_mode == "positive" or manifest.get("download_scenario") == case["scene"],
           "P10_exact_case_scene")
    business = [target for target in manifest.get("download_targets", []) if target.get("scope") == "business"]
    V.need(len(business) == 2 and {t.get("name") for t in business} == {"download", "download-proxy-only"},
           "P10_exact_download_targets")
    targets = {target["name"]: urlsplit(target["url"]) for target in business}
    for name, url in targets.items():
        V.need(url.scheme == "https" and url.hostname == f"{name}.business.{manifest['run_id']}.targetlab.test" and
               url.port is not None and 1 <= url.port <= 65535 and not url.path and not url.query and not url.fragment and
               url.username is None and url.password is None, "P10_exact_download_targets")
    expanded = dict(manifest, targets=list(manifest["targets"]) + business)
    original = expected_yaml(expanded, tls_identity_evidence=True, tls_override_destination=True)
    original = original.replace(b"    proxies: [controlled-proxy, DIRECT]\n",
                                ("    proxies: [" + ", ".join(case["members"]) + "]\n").encode(), 1)
    return original.split(b"rules:\n", 1)[0] + (
        f"rules:\n  - DOMAIN,{targets['download'].hostname},Review\n"
        f"  - DOMAIN,{targets['download-proxy-only'].hostname},controlled-proxy\n"
        "  - MATCH,REJECT\n").encode()


def physical_tls_identity_evidence(batch):
    """Only an exact hash-bound physical contract selects the TCP SNI oracle."""
    extension = V.b64(batch["physical_extension_base64"], 65536)
    physical = V.json_bytes(extension)
    V.need(isinstance(physical, dict) and type(physical.get("schema_version")) is int and
           V.sha(extension) == batch["physical_extension_sha256"] and
           (physical == PHYSICAL or physical == PHYSICAL_V2 and physical.get("tls_identity_evidence") is True),
           "physical_transport_frozen_before_run")
    return physical.get("tls_identity_evidence") is True


def validate_batch(body):
    value = V.json_bytes(body)
    V.need(value["schema_version"] == 1, "physical_input_schema")
    pairs = planned(value["global_run_id"], value["mode"])
    V.need(V.sha(V.b64(value["contract_v1_base64"], 65536)) == V.V1_SHA and
           V.sha(V.b64(value["contract_v2_base64"], 65536)) == V.V2_SHA, "frozen_contract_bytes")
    physical_tls_identity_evidence(value)
    for key in ("main_apk_sha256", "test_apk_sha256"):
        V.need(re.fullmatch(r"[0-9a-f]{64}", value[key]) is not None, "physical_APK_hash")
    V.need(len(value["pairs"]) == len(pairs), "all_selected_pairs_required")
    by_id = {p["pair_id"]: p for p in value["pairs"]}
    V.need(len(by_id) == len(pairs) and set(by_id) == {p["pair_id"] for p in pairs}, "pair_unique_complete_schedule")
    for pair in pairs:
        validate_peer(by_id[pair["pair_id"]], pair)
    V.need(len({p["ca_sha256"] for p in value["pairs"]}) == len(pairs) and
           len({p["tls_leaf_sha256"] for p in value["pairs"]}) == len(pairs), "fresh_TLS_each_pair")
    return value


def prepare(global_run, mode, peers, contract, extension, app, test, *, tls_identity_evidence=False):
    V.need(V.sha(contract) == V.V1_SHA and V.sha(extension) == V.V2_SHA, "original_frozen_contracts_required")
    V.need(type(tls_identity_evidence) is bool, "explicit_TLS_identity_boolean")
    physical = V.go_json(PHYSICAL_V2 if tls_identity_evidence else PHYSICAL, sort=True)
    value = {"schema_version": 1, "global_run_id": global_run, "mode": mode,
             "contract_v1_base64": ENCODE(contract), "contract_v2_base64": ENCODE(extension),
             "physical_extension_base64": ENCODE(physical), "physical_extension_sha256": V.sha(physical),
             "main_apk_sha256": V.sha(app), "test_apk_sha256": V.sha(test), "pairs": peers}
    body = V.go_json(value, sort=True)
    V.need(len(body) <= 4*1024*1024, "Android_fixture_size")
    validate_batch(body)
    return body


def raw_bundle(batch, pair_id, source_raw, proxy_raw, *, arm_run=None, cleanup_raw=None):
    """Wrap exact independent arrays; neither manufacture nor filter receipts."""
    entries = {p["pair_id"]: p for p in batch["pairs"]}
    V.need(pair_id in entries, "owned_pair_only")
    sources, proxies = V.json_bytes(source_raw), V.json_bytes(proxy_raw)
    V.need(isinstance(sources, list) and len(sources) <= 512 and isinstance(proxies, list) and len(proxies) <= 1024, "bounded_peer_receipts")
    value = {"schema_version": 1, "pair_id": pair_id, "manifest_sha256": entries[pair_id]["manifest_sha256"],
             "source_receipts": sources, "proxy_receipts": proxies,
             "source_file_sha256": V.sha(source_raw), "proxy_file_sha256": V.sha(proxy_raw)}
    if arm_run is not None:
        V.need(arm_run == arm_id(batch["global_run_id"], pair_id, "native_fallback"), "exact_native_fallback_arm")
        value["arm_run_id"] = arm_run
    else:
        V.need(cleanup_raw is not None, "closed_peer_receipts_required")
        cleanup = V.json_bytes(cleanup_raw)
        resources = cleanup["resources"]
        V.need(cleanup["pair_id"] == pair_id and cleanup["cleanup_known"] is True and cleanup["stdin_reader_terminated"] is True and
               0 <= cleanup["elapsed_ms"] <= 5000 and resources["close_requested"] is True and
               resources["close_completed"] is True and resources["active_connections"] == 0, "actual_peer_closed_zero_connections")
        value["peer_cleanup"] = cleanup
        value["cleanup_file_sha256"] = V.sha(cleanup_raw)
    return V.go_json(value, sort=True)


class DeviceFiles:
    """Only exact app-owned files. No install/clear/Stop/Confirm or generic shell."""
    def __init__(self, adb, serial):
        V.need(Path(adb).is_file() and isinstance(serial, str) and re.fullmatch(r"[-A-Za-z0-9_.:]+", serial), "explicit_adb_device")
        self.prefix = [str(adb), "-s", serial]

    def call(self, tail, *, body=None):
        result = subprocess.run(self.prefix+tail, input=body, stdout=subprocess.PIPE, stderr=subprocess.PIPE, timeout=10, check=False)
        V.need(result.returncode == 0, "owned_device_file_exchange_failed")
        V.need(len(result.stdout) <= 4*1024*1024, "device_file_read_bound")
        return result.stdout

    def read(self, relative):
        V.need(re.fullmatch(r"(?:files/fair20|no_backup/(?:scoped-fair20|scoped-public-learning))/[0-9a-f]{16}/(?:[-a-z0-9/.]+)", relative) and ".." not in relative, "exact_private_read_path")
        return self.call(["exec-out", "run-as", "app.netpilot.android", "cat", relative])

    def stage(self, global_run, relative, body):
        V.need(re.fullmatch(r"[0-9a-f]{16}", global_run), "global_run_identity")
        V.need(relative == "batch" or re.fullmatch(r"(?:health|receipts)/[0-9a-f]{16}", relative), "exact_private_stage_path")
        V.need(0 < len(body) <= 4*1024*1024, "bounded_stage_body")
        base = f"files/fair20/{global_run}"
        directory = base if relative == "batch" else base+"/"+relative.split("/")[0]
        target = base+"/"+relative
        # Every interpolated shell token is generated from the strict patterns
        # above. Exact fresh-file checks prevent overwriting prior experiment data.
        script = (f"umask 077; test ! -L files; test ! -L files/fair20; test ! -L {base}; test ! -L {directory}; "
                  f"mkdir -p {directory}; test ! -e {target}.json; test ! -L {target}.json; test ! -e {target}.sha256; test ! -L {target}.sha256; "
                  f"test ! -e {target}.pending; test ! -L {target}.pending; test ! -e {target}.hash-pending; test ! -L {target}.hash-pending; "
                  f"cat > {target}.pending; mv {target}.pending {target}.json")
        self.call(["shell", "-T", "run-as app.netpilot.android sh -ec "+shlex.quote(script)], body=body)
        hashed = V.sha(body).encode()+b"\n"
        self.call(["shell", "-T", "run-as app.netpilot.android sh -ec "+shlex.quote(f"umask 077; cat > {target}.hash-pending; mv {target}.hash-pending {target}.sha256")], body=hashed)
        observed = self.call(["exec-out", "run-as", "app.netpilot.android", "cat", target+".json"])
        V.need(observed == body, "exact_staged_bytes_readback")
        return {"private_relative_path": target+".json", "sha256": V.sha(body), "bytes": len(body), "readback_equal": True}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    sub = parser.add_subparsers(dest="action", required=True)
    p = sub.add_parser("plan"); p.add_argument("--run-id", required=True); p.add_argument("--mode", choices=("smoke", "full"), required=True); p.add_argument("--out", type=Path, required=True)
    p = sub.add_parser("prepare")
    for name in ("run-id", "mode", "peers", "contract", "extension", "app-apk", "test-apk", "out"):
        p.add_argument("--"+name, required=True, type=Path if name not in ("run-id", "mode") else str)
    p.add_argument("--tls-identity-evidence", action="store_true", help="Freeze physical v2 TCP TLS identity sniffing; omission preserves physical v1 bytes")
    p = sub.add_parser("bundle")
    for name in ("batch", "pair-id", "source-receipts", "proxy-receipts", "out"):
        p.add_argument("--"+name, required=True, type=Path if name not in ("pair-id",) else str)
    p.add_argument("--arm-run-id"); p.add_argument("--cleanup", type=Path)
    p = sub.add_parser("stage"); p.add_argument("--adb", type=Path, required=True); p.add_argument("--serial", required=True)
    p.add_argument("--run-id", required=True); p.add_argument("--relative", required=True); p.add_argument("--input", type=Path, required=True); p.add_argument("--out", type=Path, required=True)
    args = parser.parse_args()
    if args.action == "plan":
        body = V.go_json({"global_run_id": args.run_id, "mode": args.mode, "pairs": planned(args.run_id, args.mode), "formal_proof": False}, sort=True)
    elif args.action == "prepare":
        body = prepare(args.run_id, args.mode, V.read_json(args.peers), bounded_file(args.contract), bounded_file(args.extension),
                       bounded_file(args.app_apk, 512*1024*1024), bounded_file(args.test_apk, 512*1024*1024), tls_identity_evidence=args.tls_identity_evidence)
    elif args.action == "bundle":
        batch = validate_batch(bounded_file(args.batch))
        body = raw_bundle(batch, args.pair_id, bounded_file(args.source_receipts), bounded_file(args.proxy_receipts),
                          arm_run=args.arm_run_id, cleanup_raw=bounded_file(args.cleanup) if args.cleanup else None)
    else:
        body = V.go_json(DeviceFiles(args.adb, args.serial).stage(args.run_id, args.relative, bounded_file(args.input)), sort=True)
    write_new(args.out, body)
    print(json.dumps({"output": str(args.out), "sha256": V.sha(body), "formal_proof": False}))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
