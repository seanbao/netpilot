"""Count/identity corruption controls; fixtures here are not device evidence."""
import copy
import importlib.util
import json
from pathlib import Path
import tempfile
import unittest

SCRIPT = Path(__file__).resolve().parents[1] / "targetlab/verify_datagram_forwarding.py"
SPEC = importlib.util.spec_from_file_location("datagram_forwarding", SCRIPT)
AUDIT = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(AUDIT)


def fixture(source_quic_trace=False, family="ipv4"):
    report = {"passed": True, "run_id": "fixture-run", "manifest_sha256": "manifest",
              "address_family": family, "observations": []}
    server = {"dropped_receipts": 0, "receipts": [], "flows": [], "datagrams": []}
    if source_quic_trace:
        server["datagram_trace_version"] = 2
    for i, (protocol, proxy) in enumerate([
        ("udp_receipt", False), ("udp_receipt", True), ("http3_quic", True),
        ("http3_quic", False),
    ] * 2):
        host, port = f"{'beta' if proxy else 'alpha'}.{protocol}.fixture-run.targetlab.test", 10000 + i
        authority = f"{host}:443"
        peer = f"[fd15::2]:{port}" if family == "ipv6" else f"127.0.0.1:{port}"
        local = "[fd15::1]:443" if family == "ipv6" else "127.0.0.1:443"
        first = {"run_id": report["run_id"], "authority": authority, "session_id": f"session-{i}",
                 "protocol": protocol, "address_family": family,
                 "observed_peer": peer, "observed_local": local,
                 "scope": "business", "egress": "CONTROLLED_PROXY" if proxy else "DIRECT"}
        if proxy:
            first.update(flow_id=f"flow-{i}", association_id=f"association-{i}")
            server["flows"].append({"flow_id": first["flow_id"], "association_id": first["association_id"],
                                    "authority": authority, "outbound_local": first["observed_peer"],
                                    "outbound_remote": first["observed_local"]})
        client = {"passed": True, "hostname": host, "local_port": port, "protocol": protocol,
                  "address_family": family, "run_id": report["run_id"], "manifest_sha256": "manifest",
                  "destination": "[fc00::7]:443" if family == "ipv6" else "198.18.0.7:443",
                  "socket_scope": "ordinary_OS_socket_no_VPN_bypass", "quic_dial_calls": 1,
                  "write_trace_finalized": source_quic_trace,
                  "sent_datagram_sha256": [], "responses": []}
        upload = download = 0
        for j in range(2):
            request = f"request-{i}-{j}"
            payload = json.dumps({"run_id": report["run_id"], "request_id": request},
                                 sort_keys=True, separators=(",", ":")).encode()
            sha = AUDIT.digest(payload if protocol == "udp_receipt" else f"cipher-{i}-{j}".encode())
            client["sent_datagram_sha256"].append(sha)
            receipt = dict(first, request_id=request, payload="response", payload_sha256=AUDIT.digest(b"response"))
            response = {"receipt": receipt, "request_id": request, "verified_tls": protocol == "http3_quic",
                        "body_bytes": 8, "body_sha256": AUDIT.digest(b"response")}
            client["responses"].append(response)
            server["receipts"].append({"response": copy.deepcopy(receipt), "body_bytes": 8,
                                       "body_sha256": response["body_sha256"]})
            for stage in (["source_received"] if protocol == "udp_receipt" or source_quic_trace else []) + (["proxy_forwarded"] if proxy else []):
                packet = {"stage": stage, "protocol": protocol, "address_family": family,
                          "scope": "business", "authority": authority, "payload_sha256": sha,
                          "payload_bytes": len(payload), "observed_peer": first["observed_peer"],
                          "observed_local": first["observed_local"]}
                if stage == "proxy_forwarded":
                    packet.update(association_id=first["association_id"], flow_id=first["flow_id"])
                if source_quic_trace:
                    packet.update(sequence=len(server["datagrams"]) + 1, observed_at="2026-09-27T06:00:00Z")
                server["datagrams"].append(packet)
            upload += len(payload)
            download += 8
        report["observations"].append({"client": client, "native_flow": {
            "id": f"native-{i}", "upload": upload, "download": download,
            "metadata": {"type": "Tun", "network": "udp", "sourcePort": str(port), "host": host,
                         "sourceIP": "fdfe::1" if family == "ipv6" else "172.19.0.1",
                         "destinationIP": "fd15::1" if family == "ipv6" else "127.0.0.1"}}})
    return report, server


class DatagramForwardingAuditTests(unittest.TestCase):
    def test_ipv6_requires_actual_client_tun_and_source_socket_addresses(self):
        report, server = fixture(source_quic_trace=True, family="ipv6")
        result = AUDIT.audit(report, server, require_quic_source_trace=True)
        self.assertTrue(result["passed_scoped_receipt_audit"], result["issues"])
        for field in ["sourceIP", "destinationIP"]:
            for value in [None, "127.0.0.1", "::ffff:127.0.0.1", "example.test"]:
                with self.subTest(field=field, value=value):
                    changed = copy.deepcopy(report)
                    changed["observations"][0]["native_flow"]["metadata"][field] = value
                    self.assertFalse(AUDIT.audit(changed, server)["passed_scoped_receipt_audit"])
        for field in ["observed_peer", "observed_local"]:
            changed, changed_server = fixture(source_quic_trace=True, family="ipv6")
            # Even internally matching application receipts cannot turn IPv4 sockets into IPv6.
            for row in changed["observations"]:
                for response in row["client"]["responses"]:
                    response["receipt"][field] = "127.0.0.1:443"
            for row in changed_server["receipts"]:
                row["response"][field] = "127.0.0.1:443"
            issues = AUDIT.audit(changed, changed_server)["issues"]
            self.assertTrue(any("source did not observe IPv6" in issue for issue in issues))
        changed = copy.deepcopy(report)
        changed["observations"][0]["client"]["destination"] = "198.18.0.7:443"
        self.assertFalse(AUDIT.audit(changed, server)["passed_scoped_receipt_audit"])

    def test_counts_preserve_explicit_unproven_scopes(self):
        result = AUDIT.audit(*fixture())
        self.assertTrue(result["passed_scoped_receipt_audit"], result["issues"])
        self.assertFalse(result["direct_quic_no_duplicate_proven"])
        self.assertFalse(result["historical_anomaly_resolved"])
        self.assertFalse(result["whole_goal_complete"])

    def test_v2_covers_direct_and_proxy_quic_source_counts(self):
        result = AUDIT.audit(*fixture(source_quic_trace=True), require_quic_source_trace=True)
        self.assertTrue(result["passed_scoped_receipt_audit"], result["issues"])
        self.assertTrue(result["direct_quic_no_duplicate_proven"])
        self.assertFalse(result["historical_anomaly_resolved"])
        self.assertFalse(result["whole_goal_complete"])
        legacy = AUDIT.audit(*fixture(), require_quic_source_trace=True)
        self.assertFalse(legacy["passed_scoped_receipt_audit"])

    def test_strict_trace_rejects_client_snapshot_taken_before_socket_close(self):
        report, server = fixture(source_quic_trace=True)
        report["observations"][2]["client"].pop("write_trace_finalized")
        result = AUDIT.audit(report, server, require_quic_source_trace=True)
        self.assertFalse(result["passed_scoped_receipt_audit"])
        self.assertTrue(any("client socket must close" in issue for issue in result["issues"]))

    def test_v2_rejects_missing_duplicate_and_untraceable_quic_source_packets(self):
        for corruption in ["missing", "duplicate", "sequence", "time"]:
            with self.subTest(corruption=corruption):
                report, server = fixture(source_quic_trace=True)
                packet = next(p for p in server["datagrams"] if p["protocol"] == "http3_quic" and
                              p["stage"] == "source_received")
                if corruption == "missing":
                    server["datagrams"].remove(packet)
                elif corruption == "duplicate":
                    server["datagrams"].append(dict(packet))
                elif corruption == "sequence":
                    packet["sequence"] += 1
                else:
                    packet["observed_at"] = "not-a-time"
                if corruption in ("missing", "duplicate"):
                    for i, row in enumerate(server["datagrams"]):
                        row["sequence"] = i + 1
                result = AUDIT.audit(report, server, require_quic_source_trace=True)
                self.assertFalse(result["passed_scoped_receipt_audit"])
                self.assertFalse(result["direct_quic_no_duplicate_proven"])

    def test_duplicate_udp_and_quic_are_not_hidden_by_completed_requests(self):
        for protocol in ["udp_receipt", "http3_quic"]:
            with self.subTest(protocol=protocol):
                report, server = fixture()
                packet = next(p for p in server["datagrams"] if p["protocol"] == protocol)
                server["datagrams"].append(copy.deepcopy(packet))
                result = AUDIT.audit(report, server)
                self.assertFalse(result["passed_scoped_receipt_audit"])
                self.assertTrue(any("multiplicity" in issue for issue in result["issues"]))

    def test_replay_on_another_socket_is_not_discarded_by_flow_filter(self):
        report, server = fixture()
        packet = dict(server["datagrams"][0], observed_peer="127.0.0.1:55555", authority="other.test:443")
        server["datagrams"].append(packet)
        result = AUDIT.audit(report, server)
        self.assertTrue(any("outside its recorded flow" in issue for issue in result["issues"]))

    def test_missing_packets_unknown_payloads_and_missing_native_counts_fail(self):
        for corruption in ["missing", "unknown", "native", "trace_limit", "bytes"]:
            with self.subTest(corruption=corruption):
                report, server = fixture()
                if corruption == "missing":
                    server["datagrams"].pop(0)
                elif corruption == "unknown":
                    server["datagrams"].append(dict(server["datagrams"][0], payload_sha256="0" * 64))
                elif corruption == "native":
                    del report["observations"][0]["native_flow"]["upload"]
                elif corruption == "bytes":
                    server["datagrams"][0]["payload_bytes"] += 1
                else:
                    report["observations"][2]["client"]["sent_datagram_sha256"] *= 128
                self.assertFalse(AUDIT.audit(report, server)["passed_scoped_receipt_audit"])

    def test_external_client_files_need_one_to_one_coverage(self):
        report, server = fixture()
        manifest = json.dumps({"run_id": report["run_id"], "protocol_targets": [
            {"name": "beta" if r["client"]["hostname"].startswith("beta.") else "alpha",
             "url": "https://" + r["client"]["hostname"] + ":443", "protocol": r["client"]["protocol"],
             "address_family": "ipv4", "scope": "business"} for r in report["observations"][:4]]}).encode()
        report["manifest_sha256"] = AUDIT.digest(manifest)
        with tempfile.TemporaryDirectory() as temp:
            directory = Path(temp)
            (directory / "server").mkdir()
            (directory / "server/manifest.json").write_bytes(manifest)
            for i, row in enumerate(report["observations"]):
                row["client"]["manifest_sha256"] = report["manifest_sha256"]
                client = row["client"]
                name = "beta" if client["hostname"].startswith("beta.") else "alpha"
                (directory / f"client-{'cold' if i < 4 else 'warm'}-{name}-{client['protocol']}.json").write_text(json.dumps(client))
            (directory / "android-report.json").write_text(json.dumps(report))
            (directory / "server/protocol-evidence.json").write_text(json.dumps(server))
            self.assertTrue(AUDIT.audit_directory(directory)["passed_scoped_receipt_audit"])
            (directory / "client-cold-beta-udp_receipt.json").write_bytes((directory / "client-cold-alpha-udp_receipt.json").read_bytes())
            with self.assertRaisesRegex(ValueError, "target|coverage"):
                AUDIT.audit_directory(directory)


class MixedDatagramForwardingAuditTests(unittest.TestCase):
    approved_ipv6 = "2001:4860:4860:0::2"
    approved_ipv4 = "8.8.8.8"

    def data(self):
        report, server = fixture(source_quic_trace=True, family="ipv6")
        report.update(workload_case="ipv6-proxy-over-ipv4", control_family="ipv4",
                      address_scope="controlled-public", learning_expected=False)
        targets = []
        for row in report["observations"][:4]:
            client = row["client"]
            targets.append({"name": "beta" if client["hostname"].startswith("beta.") else "alpha",
                            "url": "https://" + client["hostname"] + ":443", "scope": "business",
                            "protocol": client["protocol"], "address_family": "ipv6",
                            "advertise_ip": self.approved_ipv6})
        report["observations"] = [r for r in report["observations"] if r["client"]["hostname"].startswith("beta.")]
        report["expected_targets"] = [{"name": "beta", "protocol": protocol, "address_family": "ipv6"}
                                      for protocol in ("udp_receipt", "http3_quic")]
        for row in report["observations"]:
            row["native_flow"]["metadata"]["destinationIP"] = self.approved_ipv6
        server["receipts"] = [r for r in server["receipts"] if r["response"]["egress"] == "CONTROLLED_PROXY"]
        authorities = {r["client"]["responses"][0]["receipt"]["authority"] for r in report["observations"]}
        server["datagrams"] = [p for p in server["datagrams"] if p["authority"] in authorities]
        for i, packet in enumerate(server["datagrams"]):
            packet["sequence"] = i + 1
        manifest = {"run_id": report["run_id"], "protocol_proxy_alias_ipv4": "", "protocol_targets": targets,
                    "dns_addresses": {"ipv4": f"{self.approved_ipv4}:1053"},
                    "socks5_addresses": {"ipv4": f"{self.approved_ipv4}:1080"}}
        return report, server, manifest

    def write(self, directory, report, server, manifest):
        manifest_raw = json.dumps(manifest).encode()
        report["manifest_sha256"] = AUDIT.digest(manifest_raw)
        (directory / "server").mkdir()
        (directory / "server/manifest.json").write_bytes(manifest_raw)
        for i, row in enumerate(report["observations"]):
            client = row["client"]
            client["manifest_sha256"] = report["manifest_sha256"]
            (directory / f"client-{'cold' if i < 2 else 'warm'}-beta-{client['protocol']}.json").write_text(json.dumps(client))
        (directory / "android-report.json").write_text(json.dumps(report))
        (directory / "server/protocol-evidence.json").write_text(json.dumps(server))

    def check(self, data, mutate_files=None, *, approved_ipv6=approved_ipv6, approved_ipv4=approved_ipv4):
        with tempfile.TemporaryDirectory() as temp:
            directory = Path(temp)
            self.write(directory, *data)
            if mutate_files:
                mutate_files(directory)
            return AUDIT.audit_directory(directory, require_quic_source_trace=True,
                                         approved_ipv6=approved_ipv6, approved_ipv4=approved_ipv4)

    def rejected(self, data, mutate_files=None):
        try:
            result = self.check(data, mutate_files)
        except (KeyError, IndexError, TypeError, ValueError):
            return
        self.assertFalse(result["passed_scoped_receipt_audit"], result)

    def test_mixed_exact_four_real_ipv6_proxy_socket_traces_pass_without_direct_claim(self):
        result = self.check(self.data())
        self.assertTrue(result["passed_scoped_receipt_audit"], result["issues"])
        self.assertEqual(len(result["observations"]), 4)
        self.assertTrue(all(r["egress"] == "CONTROLLED_PROXY" and r["address_family"] == "ipv6" for r in result["observations"]))
        self.assertFalse(result["direct_quic_no_duplicate_proven"])
        self.assertFalse(result["whole_goal_complete"])

    def test_mixed_requires_both_original_approved_addresses(self):
        for missing in ("approved_ipv6", "approved_ipv4"):
            with self.subTest(missing=missing):
                with self.assertRaisesRegex(ValueError, "requires the original approved"):
                    self.check(self.data(), **{missing: None})

    def test_missing_extra_duplicate_changed_family_control_and_unknown_case_reject(self):
        for mutation in ("missing", "duplicate", "case", "target-family", "control-family", "expected-missing", "expected-extra", "learning"):
            with self.subTest(mutation=mutation):
                report, server, manifest = self.data()
                if mutation == "missing": report["observations"].pop()
                elif mutation == "duplicate": report["observations"][1] = copy.deepcopy(report["observations"][0])
                elif mutation == "case": report["workload_case"] = "other"
                elif mutation == "target-family": report["address_family"] = "ipv4"
                elif mutation == "control-family": report["control_family"] = "ipv6"
                elif mutation == "expected-missing": report.pop("expected_targets")
                elif mutation == "expected-extra": report["expected_targets"].append(copy.deepcopy(report["expected_targets"][0]))
                else: report["learning_expected"] = True
                self.rejected((report, server, manifest))

    def test_unapproved_manifest_gua_or_ipv4_dns_socks_and_alias_reject(self):
        for mutation in ("gua", "dns_addresses", "socks5_addresses", "alias"):
            with self.subTest(mutation=mutation):
                report, server, manifest = self.data()
                if mutation == "gua": manifest["protocol_targets"][0]["advertise_ip"] = "2001:4860:4860:0::3"
                elif mutation == "alias": manifest["protocol_proxy_alias_ipv4"] = "198.51.100.2"
                else: manifest[mutation]["ipv4"] = "8.8.8.168:1053"
                self.rejected((report, server, manifest))

    def test_external_cold_warm_files_must_be_unique_exact_and_target_bound(self):
        for mutation in ("extra", "missing", "duplicate", "swap-phase-protocol"):
            def change(directory):
                a = directory / "client-cold-beta-udp_receipt.json"
                b = directory / "client-warm-beta-http3_quic.json"
                if mutation == "extra": (directory / "client-cold-alpha-udp_receipt.json").write_bytes(a.read_bytes())
                elif mutation == "missing": a.unlink()
                elif mutation == "duplicate": b.write_bytes(a.read_bytes())
                else:
                    original = a.read_bytes();a.write_bytes(b.read_bytes());b.write_bytes(original)
            with self.subTest(mutation=mutation):
                self.rejected(self.data(), change)

    def test_ipv6_native_source_proxy_egress_tls_body_and_trace_corruption_reject(self):
        for mutation in ("tun", "source", "proxy-socket", "tls", "body", "extra-packet", "missing-packet", "extra-receipt", "direct"):
            with self.subTest(mutation=mutation):
                report, server, manifest = self.data()
                row = report["observations"][0]
                if mutation == "tun": row["native_flow"]["metadata"]["sourceIP"] = "172.19.0.1"
                elif mutation == "source": row["client"]["destination"] = "198.18.0.1:443"
                elif mutation == "proxy-socket": server["flows"][0]["outbound_remote"] = "127.0.0.1:443"
                elif mutation == "tls": report["observations"][1]["client"]["responses"][0]["verified_tls"] = False
                elif mutation == "body": row["client"]["responses"][0]["body_sha256"] = "0" * 64
                elif mutation == "extra-packet": server["datagrams"].append(copy.deepcopy(server["datagrams"][0]))
                elif mutation == "missing-packet": server["datagrams"].pop(0)
                elif mutation == "extra-receipt": server["receipts"].append(copy.deepcopy(server["receipts"][0]))
                else: row["client"]["responses"][0]["receipt"]["egress"] = "DIRECT"
                for i, packet in enumerate(server["datagrams"]): packet["sequence"] = i + 1
                self.rejected((report, server, manifest))

    def test_default_full_family_cannot_silently_become_proxy_only_four(self):
        report, server, manifest = self.data()
        report.pop("workload_case");report.pop("expected_targets")
        self.rejected((report, server, manifest))



if __name__ == "__main__":
    unittest.main()
