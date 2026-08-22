#!/usr/bin/env python3
"""Audit recorded Android datagrams, without treating request success as no replay.

This joins ordinary UDP writes, native payload counters, and raw source/proxy
receipts. QUIC uses a multiset of encrypted datagram hashes. Historical v1
fixtures have no QUIC source trace; only v2 can prove its recorded source counts.
This is a receipt audit, not a replacement for device, learning, or F14 gates.
"""
import argparse
from collections import Counter
from datetime import datetime, timedelta
import hashlib
import ipaddress
import json
from pathlib import Path
from urllib.parse import urlsplit


def digest(data):
    return hashlib.sha256(data).hexdigest()


def ip_family(value, endpoint=False):
    """Read numeric socket evidence; labels and hostnames never prove a family."""
    try:
        if endpoint:
            parsed = urlsplit("//" + value)
            if parsed.username is not None or parsed.path or not 0 < parsed.port < 65536:
                return None
            value = parsed.hostname
        address = ipaddress.ip_address(value)
        if getattr(address, "ipv4_mapped", None) is not None:
            return 4
        return address.version
    except (ValueError, TypeError):
        return None


def audit(report, server, require_quic_source_trace=False):
    issues, results = [], []

    def require(condition, message):
        if not condition:
            issues.append(message)

    require(report.get("passed") is True, "Android workload did not complete")
    require(server.get("dropped_receipts") == 0, "server receipt trace is incomplete")
    trace_version = server.get("datagram_trace_version", 1)
    require(trace_version in (1, 2), "unsupported server datagram trace version")
    if require_quic_source_trace:
        require(trace_version == 2, "QUIC source packet trace required; historical v1 is insufficient")
    if trace_version == 2:
        for i, packet in enumerate(server["datagrams"]):
            require(packet.get("sequence") == i + 1, "source/proxy trace sequence is incomplete or reordered")
            try:
                observed_at = datetime.fromisoformat(packet.get("observed_at", "").replace("Z", "+00:00"))
                valid_time = observed_at.utcoffset() == timedelta(0)
            except (AttributeError, TypeError, ValueError):
                valid_time = False
            require(valid_time, "source/proxy receipt has no valid UTC observation time")
    workload_case = report.get("workload_case", "full-family")
    mixed = workload_case == "ipv6-proxy-over-ipv4"
    require(workload_case in ("full-family", "ipv6-proxy-over-ipv4"), "unknown workload case")
    require(len(report["observations"]) == (4 if mixed else 8), "exact cold/warm workload coverage required")
    if mixed:
        require(report.get("address_family") == "ipv6" and report.get("control_family") == "ipv4" and
                report.get("address_scope") == "controlled-public" and report.get("learning_expected") is False,
                "mixed workload requires IPv6 targets, approved IPv4 control and no learning")
        require(trace_version == 2, "mixed workload requires v2 source packet trace")
    elif report.get("control_family") is not None:
        require(report.get("control_family") == report.get("address_family"), "full-family control family changed")
    seen_flows, seen_requests = set(), set()
    for observation in report["observations"]:
        client, native = observation["client"], observation["native_flow"]
        label = f"{client['hostname']}:{client['local_port']}"
        require(client.get("passed") is True, f"{label}: client did not complete")
        require(client["run_id"] == report["run_id"] and
                client["manifest_sha256"] == report["manifest_sha256"],
                f"{label}: client belongs to another run or manifest")
        require(client.get("socket_scope") == "ordinary_OS_socket_no_VPN_bypass",
                f"{label}: ordinary workload socket required")
        if require_quic_source_trace:
            require(client.get("write_trace_finalized") is True,
                    f"{label}: client socket must close before finalizing its write trace")
        metadata = native["metadata"]
        require(client["address_family"] in ("ipv4", "ipv6"), f"{label}: unknown address family")
        if report.get("address_family") is not None:
            require(client["address_family"] == report["address_family"], f"{label}: workload family changed")
        require(metadata["type"].lower() == "tun" and metadata["network"] == "udp" and
                int(metadata["sourcePort"]) == client["local_port"] and
                metadata["host"] == client["hostname"],
                f"{label}: native TUN flow does not match the client")
        require(native["id"] not in seen_flows, f"{label}: native flow reused")
        seen_flows.add(native["id"])
        responses = client["responses"]
        require(len(responses) == 2, f"{label}: two requests on one session required")
        first = responses[0]["receipt"]
        if client["address_family"] == "ipv6":
            require(ip_family(client.get("destination"), endpoint=True) == 6 and
                    ip_family(metadata.get("sourceIP")) == 6 and
                    ip_family(metadata.get("destinationIP")) == 6,
                    f"{label}: IPv6 client and native source/destination socket evidence required")
            require(ip_family(first.get("observed_peer"), endpoint=True) == 6 and
                    ip_family(first.get("observed_local"), endpoint=True) == 6,
                    f"{label}: source did not observe IPv6 peers at both ends")
        for response in responses:
            receipt, request = response["receipt"], response["request_id"]
            require(request not in seen_requests, f"{label}: reused request identity")
            seen_requests.add(request)
            require(receipt["request_id"] == request and receipt["run_id"] == report["run_id"] and
                    receipt["protocol"] == client["protocol"] and
                    receipt["address_family"] == client["address_family"] and
                    receipt["scope"] == "business" and
                    receipt["authority"] == first["authority"] and
                    receipt["session_id"] == first["session_id"] and
                    receipt["egress"] == first["egress"] and
                    receipt["observed_peer"] == first["observed_peer"] and
                    receipt["observed_local"] == first["observed_local"],
                    f"{label}: request or established session identity changed")
            sources = [r for r in server["receipts"] if r["response"]["request_id"] == request]
            require(len(sources) == 1 and sources[0]["response"] == receipt and
                    sources[0]["body_sha256"] == response["body_sha256"] and
                    sources[0]["body_bytes"] == response["body_bytes"] and
                    digest(receipt["payload"].encode()) == receipt["payload_sha256"],
                    f"{label}: complete application receipt mismatch")
        proxy = first["egress"] == "CONTROLLED_PROXY"
        require(proxy or first["egress"] == "DIRECT", f"{label}: unknown egress")
        if mixed:
            require(proxy, f"{label}: mixed workload permits only the controlled proxy")
        if proxy:
            flow_id, association = first["flow_id"], first["association_id"]
            require(all(r["receipt"].get("flow_id") == flow_id and
                        r["receipt"].get("association_id") == association for r in responses),
                    f"{label}: proxy association changed")
            flows = [f for f in server["flows"] if f["flow_id"] == flow_id]
            require(len(flows) == 1 and flows[0]["association_id"] == association and
                    flows[0]["authority"] == first["authority"] and
                    flows[0]["outbound_local"] == first["observed_peer"] and
                    flows[0]["outbound_remote"] == first["observed_local"],
                    f"{label}: proxy flow does not join source sockets")
        sent = Counter(client["sent_datagram_sha256"])
        require(0 < len(client["sent_datagram_sha256"]) < 256,
                f"{label}: empty or potentially truncated client packet trace")
        row = {"client": label, "protocol": client["protocol"], "address_family": client["address_family"], "egress": first["egress"],
               "client_writes": sum(sent.values()), "stage_counts": {}}
        if client["protocol"] == "udp_receipt":
            payloads = [json.dumps({"run_id": report["run_id"], "request_id": r["request_id"]},
                                   sort_keys=True, separators=(",", ":")).encode() for r in responses]
            require([digest(p) for p in payloads] == client["sent_datagram_sha256"],
                    f"{label}: UDP write trace does not match the actual requests")
            require(native.get("upload") == sum(map(len, payloads)),
                    f"{label}: native UDP upload count is missing or differs from client writes")
            require(native.get("download") == sum(r["body_bytes"] for r in responses),
                    f"{label}: native UDP download count is missing or differs from complete replies")
            stages = ["source_received"] + (["proxy_forwarded"] if proxy else [])
        elif client["protocol"] == "http3_quic":
            require(client.get("quic_dial_calls") == 1 and all(r["verified_tls"] for r in responses),
                    f"{label}: one verified QUIC connection required")
            stages = (["source_received"] if trace_version == 2 else []) + (["proxy_forwarded"] if proxy else [])
        else:
            issues.append(f"{label}: unsupported recorded protocol")
            stages = []
        for stage in stages:
            wire = [p for p in server["datagrams"]
                    if p["stage"] == stage and p["authority"] == first["authority"] and
                    (p.get("association_id") == first.get("association_id")
                     if stage == "proxy_forwarded" else
                     p["observed_peer"] == first["observed_peer"] and
                     p["observed_local"] == first["observed_local"])]
            require(all(p["scope"] == first["scope"] and p["protocol"] == client["protocol"] and
                        p["address_family"] == client["address_family"] for p in wire),
                    f"{label}: packet scope or protocol mismatch")
            if stage == "proxy_forwarded":
                require(all(p.get("flow_id") == first["flow_id"] for p in wire),
                        f"{label}: packet belongs to a different proxy flow")
            known_payloads = [p for p in server["datagrams"]
                              if p["stage"] == stage and p["payload_sha256"] in sent]
            require(all(p in wire for p in known_payloads),
                    f"{label}: request payload also appeared outside its recorded flow")
            if client["protocol"] == "udp_receipt":
                sizes = {digest(p): len(p) for p in payloads}
                require(all(p["payload_bytes"] == sizes.get(p["payload_sha256"]) for p in wire),
                        f"{label}: UDP wire byte count differs from the request")
            observed = Counter(p["payload_sha256"] for p in wire)
            extra, missing = dict(observed - sent), dict(sent - observed)
            row["stage_counts"][stage] = {"packets": len(wire), "extra": extra, "missing": missing}
            require(not extra and not missing, f"{label}: {stage} packet multiplicity differs from client writes")
        results.append(row)
    require(Counter(r["response"]["request_id"] for r in server["receipts"] if r["response"]["scope"] == "business") ==
            Counter(seen_requests), "source business receipt coverage differs from the selected workload")
    if not mixed:
        require(Counter((r["protocol"], r["egress"]) for r in results) ==
                Counter({(protocol, egress): 2 for protocol in ("udp_receipt", "http3_quic")
                         for egress in ("DIRECT", "CONTROLLED_PROXY")}), "full-family cold/warm matrix changed")
    else:
        require(Counter(r["protocol"] for r in results) == Counter({"udp_receipt": 2, "http3_quic": 2}),
                "mixed cold/warm UDP and QUIC matrix changed")
    require(bool(results), "no recorded Android workload")
    require(any(r["protocol"] == "udp_receipt" for r in results), "no ordinary UDP count evidence")
    if require_quic_source_trace:
        require(any(r["protocol"] == "http3_quic" for r in results), "no recorded QUIC workload")
    direct_quic = [r for r in results if r["protocol"] == "http3_quic" and r["egress"] == "DIRECT"]
    return {"passed_scoped_receipt_audit": not issues, "run_id": report["run_id"],
            "issues": issues, "observations": results,
            "datagram_trace_version": trace_version,
            "direct_quic_no_duplicate_proven": bool(direct_quic) and trace_version == 2 and not issues,
            "historical_anomaly_resolved": False,
            "whole_goal_complete": False,
            "scope": "Recorded UDP client/native/source counts and QUIC forwarding only. "
                     "QUIC source counts require v2. Counts compare additional copies against actual client writes, "
                     "including QUIC's own retransmissions. This does not resolve historical anomalies, "
                     "perform a new device run, or prove full F14/E11 acceptance."}


def audit_directory(directory, require_quic_source_trace=False, *, approved_ipv6=None, approved_ipv4=None):
    report = json.loads((directory / "android-report.json").read_text())
    manifest_bytes = (directory / "server/manifest.json").read_bytes()
    manifest_hash = digest(manifest_bytes)
    if report["manifest_sha256"] != manifest_hash:
        raise ValueError("Android report is not bound to the actual server manifest")
    manifest = json.loads(manifest_bytes)
    if manifest["run_id"] != report["run_id"]:
        raise ValueError("Android run differs from the actual server manifest")
    for observation in report["observations"]:
        client = observation["client"]
        targets = [t for t in manifest["protocol_targets"] if
                   urlsplit(t["url"]).hostname == client["hostname"] and
                   t["protocol"] == client["protocol"] and t["address_family"] == client["address_family"] and
                   t["scope"] == "business"]
        if len(targets) != 1 or any(r["receipt"]["authority"] != urlsplit(targets[0]["url"]).netloc
                                    for r in client["responses"]):
            raise ValueError("Recorded client authority differs from the actual server target")
        if client["address_family"] == "ipv6":
            if ipaddress.ip_address(observation["native_flow"]["metadata"]["destinationIP"]) != ipaddress.ip_address(targets[0]["advertise_ip"]):
                raise ValueError("Native IPv6 destination differs from the actual server target")
    workload_case = report.get("workload_case", "full-family")
    if workload_case not in ("full-family", "ipv6-proxy-over-ipv4"):
        raise ValueError("Unknown workload case")
    mixed = workload_case == "ipv6-proxy-over-ipv4"
    family = report.get("address_family")
    if family not in ("ipv4", "ipv6"):
        raise ValueError("Workload target family is required")
    names = ("beta",) if mixed else ("alpha", "beta")
    expected_targets = [{"name": name, "protocol": protocol, "address_family": family}
                        for name in names for protocol in ("udp_receipt", "http3_quic")]
    if mixed or "expected_targets" in report:
        actual_targets = report.get("expected_targets")
        if (type(actual_targets) is not list or any(type(t) is not dict or set(t) != {"name", "protocol", "address_family"} for t in actual_targets) or
                Counter((t["name"], t["protocol"], t["address_family"]) for t in actual_targets) !=
                Counter((t["name"], t["protocol"], t["address_family"]) for t in expected_targets)):
            raise ValueError("Expected target selection is missing, duplicated or changed")
    selected = [target for target in manifest["protocol_targets"] if target["scope"] == "business" and
                target["address_family"] == family and target.get("name") in names and
                target["protocol"] in ("udp_receipt", "http3_quic")]
    if Counter((t["name"], t["protocol"], t["address_family"]) for t in selected) != Counter(
            (t["name"], t["protocol"], t["address_family"]) for t in expected_targets):
        raise ValueError("Manifest target matrix is missing or ambiguous")
    target_by_host = {(urlsplit(t["url"]).hostname, t["protocol"]): t for t in selected}
    if len(target_by_host) != len(expected_targets):
        raise ValueError("Manifest target authorities are ambiguous")
    if mixed:
        if family != "ipv6" or report.get("control_family") != "ipv4":
            raise ValueError("Mixed workload must use IPv6 targets and IPv4 control")
        if approved_ipv6 is None or approved_ipv4 is None:
            raise ValueError("Mixed workload requires the original approved IPv6 target and IPv4 control addresses")
        approved_v6 = ipaddress.IPv6Address(approved_ipv6)
        approved_v4 = ipaddress.IPv4Address(approved_ipv4)
        if (not approved_v6.is_global or approved_v6.is_multicast or approved_v6.scope_id is not None or
                not approved_v4.is_global or approved_v4.is_multicast):
            raise ValueError("Mixed workload requires public unicast addresses")
        for target in manifest["protocol_targets"]:
            if target["scope"] == "business" and target["address_family"] == "ipv6":
                if ipaddress.ip_address(target["advertise_ip"]) != approved_v6:
                    raise ValueError("Mixed workload target differs from approved IPv6")
        for key in ("dns_addresses", "socks5_addresses"):
            endpoint = urlsplit("//" + manifest[key]["ipv4"])
            if (endpoint.username is not None or endpoint.path or not 0 < endpoint.port < 65536 or
                    ipaddress.ip_address(endpoint.hostname) != approved_v4):
                raise ValueError("Mixed workload control differs from approved IPv4")
        if manifest.get("protocol_proxy_alias_ipv4", ""):
            raise ValueError("Mixed workload cannot use a learning alias")
    expected_files = {f"client-{phase}-{name}-{protocol}.json": (name, protocol)
                      for phase in ("cold", "warm") for name in names for protocol in ("udp_receipt", "http3_quic")}
    paths = list(directory.glob("client-*.json"))
    if {path.name for path in paths} != set(expected_files):
        raise ValueError("External client cold/warm file coverage changed")
    external_matches = []
    for path in directory.glob("client-*.json"):
        client = json.loads(path.read_text())
        target = target_by_host.get((client["hostname"], client["protocol"]))
        if target is None or (target["name"], client["protocol"]) != expected_files[path.name] or client["address_family"] != family:
            raise ValueError("External client target or family differs from its selected cold/warm slot")
        matches = [i for i, o in enumerate(report["observations"]) if o["client"] == client]
        if len(matches) != 1:
            raise ValueError(f"External client is absent or ambiguous: {path.name}")
        external_matches.extend(matches)
    paths = list(directory.glob("client-*.json"))
    if len(paths) != len(report["observations"]) or len(set(external_matches)) != len(paths):
        raise ValueError("External client file coverage differs from Android observations")
    result = audit(report, json.loads((directory / "server/protocol-evidence.json").read_text()),
                   require_quic_source_trace=require_quic_source_trace)
    result["input_sha256"] = {str(p.relative_to(directory)): digest(p.read_bytes()) for p in
                              [directory / "android-report.json", directory / "server/manifest.json",
                               directory / "server/protocol-evidence.json", *sorted(paths)]}
    return result


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("run_directory", type=Path)
    parser.add_argument("--require-quic-source-trace", action="store_true",
                        help="Reject historical v1 evidence without QUIC source packet counts")
    parser.add_argument("--approved-ipv6", help="IPv6 target approved for the original mixed-family run")
    parser.add_argument("--approved-ipv4", help="IPv4 control endpoint approved for the original mixed-family run")
    args = parser.parse_args()
    try:
        result = audit_directory(args.run_directory, require_quic_source_trace=args.require_quic_source_trace,
                                 approved_ipv6=args.approved_ipv6, approved_ipv4=args.approved_ipv4)
    except (KeyError, IndexError, TypeError, ValueError, OSError) as error:
        result = {"passed_scoped_receipt_audit": False, "error": str(error), "whole_goal_complete": False}
    print(json.dumps(result, indent=2, sort_keys=True))
    raise SystemExit(0 if result["passed_scoped_receipt_audit"] else 1)
