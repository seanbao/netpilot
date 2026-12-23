"""Offline synthetic report controls. Never physical or measured acceptance."""
import base64
import copy
import importlib.util
import json
import os
from pathlib import Path
import sys
import ssl
import tempfile
import unittest
from unittest import mock

ROOT = Path(__file__).resolve().parents[2]
sys.path.insert(0, str(ROOT/"scripts/targetlab"))
import android_scoped_authority_fair20 as A
import verify_android_scoped_authority_fair20_report as D
import verify_scoped_authority_fair20_report as V

SPEC = importlib.util.spec_from_file_location("existing_fair20_controls", ROOT/"scripts/tests/test_scoped_authority_fair20_report.py")
EXISTING = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(EXISTING)


PROFILE_SETTINGS_CAPTURE_SCHEMA_SHA = "4d5bdb225d7b755c10980a74aeff8cf70a382d17d037f306cede8a2e39dd461f"



class AndroidFair20Controls(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.protocol = V.Protocol((ROOT/"contracts/netpilot/v1/schema.pb").read_bytes())
        # Public certificate bytes only; no private key or network request.
        roots = ssl.create_default_context().get_ca_certs(binary_form=True)
        if not roots:
            raise RuntimeError("offline fixture controls need one public system trust certificate")
        cls.ca = ssl.DER_cert_to_PEM_cert(roots[0])

    def reject(self, label, function):
        with self.assertRaisesRegex(V.Rejected, label):
            function()

    def test_current_and_named_historical_descriptors_remain_exactly_isolated(self):
        current = (ROOT/"contracts/netpilot/v1/schema.pb").read_bytes()
        fixture_dir = ROOT/"scripts/targetlab/descriptor_snapshots"
        versions = [
            (V.Protocol, current, "current_schema_descriptor_hash", V.SCHEMA_SHA),
            (V.HistoricalPreVPNContinuityProtocol, (fixture_dir / "pre-vpn-continuity-224c.schema.pb").read_bytes(),
             "historical_pre_vpn_continuity_schema_descriptor_hash", V.HISTORICAL_PRE_VPN_CONTINUITY_SCHEMA_SHA),
            (V.HistoricalPreTCPConnectProtocol, (fixture_dir / "pre-tcp-connect-ca80.schema.pb").read_bytes(),
             "historical_pre_tcp_connect_schema_descriptor_hash", V.HISTORICAL_PRE_TCP_CONNECT_SCHEMA_SHA),
            (V.HistoricalPrePacingProtocol, (fixture_dir / "pre-trial-pacing-5d3f.schema.pb").read_bytes(),
             "historical_pre_pacing_schema_descriptor_hash", V.HISTORICAL_PRE_PACING_SCHEMA_SHA),
            (V.HistoricalPreContextProtocol, (fixture_dir / "pre-selection-context-0f26.schema.pb").read_bytes(),
             "historical_pre_context_schema_descriptor_hash", V.HISTORICAL_PRE_CONTEXT_SCHEMA_SHA),
            (V.HistoricalPreStartupCheckProtocol, (fixture_dir / "pre-startup-check-08f7.schema.pb").read_bytes(),
             "historical_pre_startup_check_schema_descriptor_hash", V.HISTORICAL_PRE_STARTUP_CHECK_SCHEMA_SHA),
            (V.HistoricalPreHandshakeProtocol, (fixture_dir / "pre-background-handshake-f83f.schema.pb").read_bytes(),
             "historical_pre_handshake_schema_descriptor_hash", V.HISTORICAL_PRE_HANDSHAKE_SCHEMA_SHA),
            (V.HistoricalPreRaceSkipProtocol, (fixture_dir / "pre-race-skip-f9c3.schema.pb").read_bytes(),
             "historical_pre_race_skip_schema_descriptor_hash", V.HISTORICAL_PRE_RACE_SKIP_SCHEMA_SHA),
            (V.HistoricalPreDirectFamilyProtocol, (fixture_dir / "pre-direct-family-c938.schema.pb").read_bytes(),
             "historical_pre_direct_family_schema_descriptor_hash", V.HISTORICAL_PRE_DIRECT_FAMILY_SCHEMA_SHA),
            (V.HistoricalPreSelectionDetailProtocol, (fixture_dir / "pre-selection-detail-d71f.schema.pb").read_bytes(),
             "historical_pre_selection_detail_schema_descriptor_hash", V.HISTORICAL_PRE_SELECTION_DETAIL_SCHEMA_SHA),
            (V.HistoricalPreMonitorBatchProtocol, (fixture_dir / "pre-monitor-batch-3677.schema.pb").read_bytes(),
             "historical_pre_monitor_batch_schema_descriptor_hash", V.HISTORICAL_PRE_MONITOR_BATCH_SCHEMA_SHA),
            (V.HistoricalPreTLSRaceProtocol, (fixture_dir / "pre-tls-race-a7de.schema.pb").read_bytes(),
             "historical_pre_tls_race_schema_descriptor_hash", V.HISTORICAL_PRE_TLS_RACE_SCHEMA_SHA),
            (V.HistoricalPreLiveSelectorsProtocol, (fixture_dir / "pre-live-selectors-25f7.schema.pb").read_bytes(),
             "historical_pre_live_selectors_schema_descriptor_hash", V.HISTORICAL_PRE_LIVE_SELECTORS_SCHEMA_SHA),
            (V.HistoricalPreSelectorOverridesProtocol, (fixture_dir / "pre-selector-overrides-fa17.schema.pb").read_bytes(),
             "historical_pre_selector_overrides_schema_descriptor_hash", V.HISTORICAL_PRE_SELECTOR_OVERRIDES_SCHEMA_SHA),
            (V.HistoricalPreTrustedLANSubscriptionProtocol, (fixture_dir/"pre-trusted-lan-subscription-75b9.schema.pb").read_bytes(),
             "historical_pre_trusted_lan_subscription_schema_descriptor_hash", V.HISTORICAL_PRE_TRUSTED_LAN_SUBSCRIPTION_SCHEMA_SHA),
            (V.HistoricalPreSubscriptionCheckProtocol, (fixture_dir/"pre-subscription-check-ed03.schema.pb").read_bytes(),
             "historical_pre_subscription_check_schema_descriptor_hash", V.HISTORICAL_PRE_SUBSCRIPTION_CHECK_SCHEMA_SHA),
            (V.HistoricalPreProfileIntroductionProtocol, (fixture_dir/"pre-profile-introduction-66d6.schema.pb").read_bytes(),
             "historical_pre_profile_introduction_schema_descriptor_hash", V.HISTORICAL_PRE_PROFILE_INTRODUCTION_SCHEMA_SHA),
            (V.HistoricalPreAddressLookupProtocol, (fixture_dir/"pre-address-lookup-5adc.schema.pb").read_bytes(),
             "historical_pre_address_lookup_schema_descriptor_hash", V.HISTORICAL_PRE_ADDRESS_LOOKUP_SCHEMA_SHA),
            (V.HistoricalPreDraftMetadataProtocol, (fixture_dir/"pre-draft-metadata-acec.schema.pb").read_bytes(),
             "historical_pre_draft_metadata_schema_descriptor_hash", V.HISTORICAL_PRE_DRAFT_METADATA_SCHEMA_SHA),
            (V.HistoricalPreReceiptProtocol, (fixture_dir/"pre-receipt-8c15.schema.pb").read_bytes(),
             "historical_pre_receipt_schema_descriptor_hash", V.HISTORICAL_PRE_RECEIPT_SCHEMA_SHA),
            (V.HistoricalP11Protocol, (fixture_dir/"p11-3080.schema.pb").read_bytes(),
             "historical_p11_schema_descriptor_hash", V.HISTORICAL_P11_SCHEMA_SHA),
            (V.HistoricalOwnerCycleProtocol, (fixture_dir/"owner-cycle-d4fd.schema.pb").read_bytes(),
             "historical_owner_cycle_schema_descriptor_hash", V.HISTORICAL_OWNER_CYCLE_SCHEMA_SHA),
            (V.HistoricalAuthorityProtocol, (fixture_dir/"authority-ccf9.schema.pb").read_bytes(),
             "historical_authority_schema_descriptor_hash", V.HISTORICAL_AUTHORITY_SCHEMA_SHA),
            (V.HistoricalSixCountProtocol, (fixture_dir/"six-count-d52e.schema.pb").read_bytes(),
             "historical_six_count_schema_descriptor_hash", V.HISTORICAL_SIX_COUNT_SCHEMA_SHA),
        ]
        self.assertEqual(V.SCHEMA_SHA, "cff21ae04dc8a11fcb8402e131eb69df189b895635ff34b6869da32096ac4e25")
        self.assertEqual(V.HISTORICAL_PRE_VPN_CONTINUITY_SCHEMA_SHA, "224c0ef5a8b8f271c2c866a50e0a3ac3bcc96df60e4b1c8ecae42a833cdef9be")
        self.assertEqual(V.HISTORICAL_PRE_TCP_CONNECT_SCHEMA_SHA, "ca80b13901e6ac7c187925b102fb08f0a25b8ec18d7e97f02428bd6580ad5ae1")
        self.assertEqual(V.HISTORICAL_PRE_PACING_SCHEMA_SHA, "5d3f363dfdf744c01b3962a74df0828b4c7b0172d6d8f000d317ae9519fee4a7")
        self.assertEqual(V.HISTORICAL_PRE_CONTEXT_SCHEMA_SHA, "0f26843f68615b07afa2d3b83d1ced0d4b9ec34f73859b754b133eb94ea87b45")
        self.assertEqual(V.HISTORICAL_PRE_STARTUP_CHECK_SCHEMA_SHA, "08f7cb153cb1649d6e3458daf1facbd4d507a263f0afc1f176a07f16d1121df7")
        self.assertEqual(V.HISTORICAL_PRE_HANDSHAKE_SCHEMA_SHA, "f83f5627be16af3370ce0ed2bf334be48f34e94f88efd889c9ced521aabc8cb2")
        self.assertEqual(V.HISTORICAL_PRE_RACE_SKIP_SCHEMA_SHA, "f9c3949d336be8deb2d21ef15a0b98f35e6e92fa81a30dd97945e05151646afe")
        self.assertEqual(V.HISTORICAL_PRE_DIRECT_FAMILY_SCHEMA_SHA, "c9388e9c5f3ed71c148764d26f72e803ad0288cee05f65ed82f8b5c0f0c41041")
        self.assertEqual(V.HISTORICAL_PRE_SELECTION_DETAIL_SCHEMA_SHA, "d71f24c9fb46b8aa54fad9b00cc222afb00bdaf2477d4373f652e78156def6bf")
        self.assertEqual(V.HISTORICAL_PRE_LIVE_SELECTORS_SCHEMA_SHA, "25f703ec7d12009bf28b946a23c35bce56748ea50e344eb0f38652e79ad898aa")
        self.assertEqual(V.HISTORICAL_PRE_SELECTOR_OVERRIDES_SCHEMA_SHA, "fa1717cbcc90764e303c58f01b7c88b5fe30f42d2621880c4f7fcfe07773edee")
        self.assertEqual(V.HISTORICAL_PRE_TRUSTED_LAN_SUBSCRIPTION_SCHEMA_SHA, "75b9ca5963a314ad12416f48c52862297124a6f98df285278aa9a0efee5de07b")
        self.assertEqual(V.HISTORICAL_PRE_SUBSCRIPTION_CHECK_SCHEMA_SHA, "ed03751571368d80505cc4d7de042a679408515cb9d14691b6b6307849c50504")
        self.assertEqual(V.HISTORICAL_PRE_PROFILE_INTRODUCTION_SCHEMA_SHA, "66d60a49380790429f1a97773bb7b7f11b46b404e1d09081153b5ece70b0b6e8")
        self.assertEqual(V.HISTORICAL_PRE_ADDRESS_LOOKUP_SCHEMA_SHA, "5adc43c712acef43c49f40aafd9265576b6b3fb1da39098a4113f4b8b1fb20fa")
        self.assertEqual(V.HISTORICAL_PRE_DRAFT_METADATA_SCHEMA_SHA, "acec89af195f7f17931dee75da2645327cf5c8bbfa3f9583695f4e47b3ae5479")
        self.assertEqual(V.HISTORICAL_P11_SCHEMA_SHA, "3080db6d04f2b02132fd754bc1a506aa93b61a546a44ab61813b2662f0e9af48")
        self.assertEqual(V.HISTORICAL_OWNER_CYCLE_SCHEMA_SHA, "d4fda0574594aeee54406b080a271a0fc9071cdd4fa4378b3edfb056f92e1c11")
        self.assertEqual(V.HISTORICAL_AUTHORITY_SCHEMA_SHA, "ccf9eb9e94212d571dabc615f59f701bb143c59f073ffca820f4e6f87f2e5a46")
        self.assertEqual(V.HISTORICAL_SIX_COUNT_SCHEMA_SHA, "d52e035864bb0c552f618cf6a44ad10ecf9d175604fd9b46ed6c695c961241ad")
        for reader, descriptor, label, expected_sha in versions:
            with self.subTest(reader=reader.__name__):
                self.assertEqual(V.sha(descriptor), expected_sha)
                self.assertEqual(reader(descriptor).fingerprint, "sha256:" + expected_sha)
                for other_reader, other_descriptor, _, _ in versions:
                    if other_reader is not reader:
                        self.reject(label, lambda: reader(other_descriptor))
                self.reject(label, lambda: reader(descriptor + b"\x00"))
                self.reject(label, lambda: reader(b""))

    def test_original_version_wire_headers_cannot_borrow_another_descriptor(self):
        fixture_dir = ROOT/"scripts/targetlab/descriptor_snapshots"
        protocols = [self.protocol,
                     V.HistoricalPreVPNContinuityProtocol((fixture_dir / "pre-vpn-continuity-224c.schema.pb").read_bytes()),
                     V.HistoricalPreTCPConnectProtocol((fixture_dir / "pre-tcp-connect-ca80.schema.pb").read_bytes()),
                     V.HistoricalPreLiveSelectorsProtocol((fixture_dir/"pre-live-selectors-25f7.schema.pb").read_bytes()),
                     V.HistoricalPreTrustedLANSubscriptionProtocol((fixture_dir/"pre-trusted-lan-subscription-75b9.schema.pb").read_bytes()),
                     V.HistoricalPreSubscriptionCheckProtocol((fixture_dir/"pre-subscription-check-ed03.schema.pb").read_bytes()),
                     V.HistoricalPreProfileIntroductionProtocol((fixture_dir/"pre-profile-introduction-66d6.schema.pb").read_bytes()),
                     V.HistoricalPreAddressLookupProtocol((fixture_dir/"pre-address-lookup-5adc.schema.pb").read_bytes()),
                     V.HistoricalPreDraftMetadataProtocol((fixture_dir/"pre-draft-metadata-acec.schema.pb").read_bytes()),
                     V.HistoricalP11Protocol((fixture_dir/"p11-3080.schema.pb").read_bytes()),
                     V.HistoricalOwnerCycleProtocol((fixture_dir/"owner-cycle-d4fd.schema.pb").read_bytes()),
                     V.HistoricalAuthorityProtocol((fixture_dir/"authority-ccf9.schema.pb").read_bytes()),
                     V.HistoricalSixCountProtocol((fixture_dir/"six-count-d52e.schema.pb").read_bytes())]
        for producer in protocols:
            request = {"protocol_version": 1, "schema_fingerprint": producer.fingerprint,
                       "request_id": "exact-schema:unit", "deadline_unix_ms": 100,
                       "execute": {"read_enhancement_grants": {"profile_id": "owned"}}}
            response = {"protocol_version": 1, "schema_fingerprint": producer.fingerprint,
                        "request_id": request["request_id"], "completed_unix_ms": 99,
                        "execute": {"read_enhancement_grants": {"profile_id": "owned"}}}
            record = {"request_base64": A.ENCODE(EXISTING.encode_message(producer, "RequestEnvelope", request)),
                      "response_base64": A.ENCODE(EXISTING.encode_message(producer, "ResponseEnvelope", response))}
            self.assertEqual(D.wire(record, producer, set())[0], "read_enhancement_grants")
            for consumer in protocols:
                if consumer is not producer:
                    self.reject("wire_exact_current_schema", lambda: D.wire(record, consumer, set()))
                    mixed = dict(response, schema_fingerprint=consumer.fingerprint)
                    tampered = dict(record, response_base64=A.ENCODE(EXISTING.encode_message(producer, "ResponseEnvelope", mixed)))
                    self.reject("wire_exact_current_schema", lambda: D.wire(tampered, producer, set()))

    def test_P11_history_fields_decode_only_with_P11_or_later_descriptors(self):
        fixture_dir = ROOT/"scripts/targetlab/descriptor_snapshots"
        histories = [V.HistoricalOwnerCycleProtocol((fixture_dir/"owner-cycle-d4fd.schema.pb").read_bytes()),
                     V.HistoricalAuthorityProtocol((fixture_dir/"authority-ccf9.schema.pb").read_bytes()),
                     V.HistoricalSixCountProtocol((fixture_dir/"six-count-d52e.schema.pb").read_bytes())]
        additions = [
            {"rule_type": "RuleSet", "rule_provider_name": "owned-domains", "rule_provider_revision": ""},
            {"ordinary_observation": {"configuration_source_kind": "subscription", "configuration_source_name": "",
                                      "subscription_url_sha256": "sha256:" + "a"*64}},
        ]
        for fields in additions:
            body = EXISTING.encode_message(self.protocol, "RuntimeTargetEvent", fields)
            self.assertTrue(body)
            current = self.protocol.decode("RuntimeTargetEvent", body)
            for key, value in fields.items():
                # Proto3 default strings are omitted by a producer, not backfilled.
                if value != "":
                    self.assertEqual(current[key], value)
            p11 = V.HistoricalP11Protocol((fixture_dir/"p11-3080.schema.pb").read_bytes())
            self.assertEqual(current, p11.decode("RuntimeTargetEvent", body))
            for historical in histories:
                self.reject("protobuf_unknown_current_field", lambda: historical.decode("RuntimeTargetEvent", body))

    def test_exact_Android_schedule_and_smoke_denominators(self):
        full = A.planned("0123456789abcdef")
        smoke = A.planned("0123456789abcdef", "smoke")
        self.assertEqual(60, len(full)); self.assertEqual(3, len(smoke))
        rows = [{"cell": cell} for pair in full for cell in pair["cells"]]
        V.grid(rows)
        self.assertEqual(24, sum(len(pair["cells"]) for pair in smoke))
        self.reject("full_480_rows_required", lambda: V.grid(rows[:-1]))
        duplicate = copy.deepcopy(rows); duplicate[-1] = duplicate[0]
        self.reject("duplicate_request_id", lambda: V.grid(duplicate))

    def legacy_instrumentation_argv(self, mode="smoke"):
        return ["owned-adb", "-s", "owned-device", "shell", "am", "instrument", "-w", "-r", "-e", "class", D.CLASS+"#"+D.TEST,
                "-e", "netpilotScopedFair20", "true", "-e", "netpilotScopedFair20Run", "0123456789abcdef",
                "-e", "netpilotScopedFair20Mode", mode, "-e", "netpilotScopedFair20Fixture", "fair20/0123456789abcdef/batch.json",
                "-e", "netpilotScopedFair20FixtureSha256", "a"*64, "app.netpilot.android.test/androidx.test.runner.AndroidJUnitRunner"]

    def test_selection_diagnostics_default_preserves_exact_original_argv(self):
        for mode in ("smoke", "full"):
            args = ("owned-adb", "owned-device", "0123456789abcdef", mode, "a"*64)
            self.assertEqual(self.legacy_instrumentation_argv(mode), A.instrumentation_argv(*args))
            self.assertEqual(A.instrumentation_argv(*args), A.instrumentation_argv(*args, selection_diagnostics=False))
        original = self.legacy_instrumentation_argv()
        actual = A.instrumentation_argv("owned-adb", "owned-device", "0123456789abcdef", "smoke", "a"*64, selection_diagnostics=True)
        self.assertEqual(original[:-1]+["-e", "netpilotScopedFair20SelectionCapture", "true"]+original[-1:], actual)
        self.assertEqual(1, actual.count("netpilotScopedFair20SelectionCapture"))

    def test_selection_diagnostics_only_explicit_boolean_smoke(self):
        for bad in (1, "true", None):
            self.reject("explicit_selection_diagnostics_boolean", lambda bad=bad:
                        A.instrumentation_argv("adb", "serial", "0123456789abcdef", "smoke", "a"*64, selection_diagnostics=bad))
        self.reject("selection_diagnostics_smoke_only", lambda:
                    A.instrumentation_argv("adb", "serial", "0123456789abcdef", "full", "a"*64, selection_diagnostics=True))

    def test_verifier_selection_diagnostics_provenance_must_match_exact_command(self):
        batch = {"global_run_id": "0123456789abcdef", "mode": "smoke"}
        original = self.legacy_instrumentation_argv()
        explicit = original[:-1]+["-e", "netpilotScopedFair20SelectionCapture", "true"]+original[-1:]
        for field, argv, enabled in (({}, original, False), ({"selection_diagnostics": False}, original, False),
                                     ({"selection_diagnostics": True}, explicit, True)):
            provenance = dict(field, device_serial="owned-device", instrumentation_argv=argv)
            self.assertIs(enabled, D.verify_instrumentation_argv(provenance, batch, "a"*64))
        for field, argv in (({}, explicit), ({"selection_diagnostics": False}, explicit),
                            ({"selection_diagnostics": True}, original),
                            ({"selection_diagnostics": True}, explicit[:-1]+["-e", "netpilotScopedFair20SelectionCapture", "true"]+explicit[-1:]),
                            ({"selection_diagnostics": True}, explicit[:-2]+["false"]+explicit[-1:])):
            provenance = dict(field, device_serial="owned-device", instrumentation_argv=argv)
            self.reject("actual_exact_instrumentation_argv_selection_diagnostics", lambda provenance=provenance:
                        D.verify_instrumentation_argv(provenance, batch, "a"*64))
        for bad in (1, "true", None):
            self.reject("explicit_selection_diagnostics_boolean", lambda bad=bad:
                        D.verify_instrumentation_argv({"selection_diagnostics": bad}, batch, "a"*64))
        self.reject("selection_diagnostics_smoke_only", lambda:
                    D.verify_instrumentation_argv({"selection_diagnostics": True}, dict(batch, mode="full"), "a"*64))

    def test_actual_nonlocal_addresses_cannot_be_documentation_or_private_aliases(self):
        for address in ("127.0.0.1", "10.101.4.134", "172.31.1.1", "192.168.0.233", "100.64.0.1", "198.18.0.1", "198.51.100.20", "203.0.113.3", "169.254.1.1", "224.0.0.1"):
            self.reject("positive_target_must_be_nonlocal", lambda address=address: A.public_ipv4(address))
        self.assertEqual("93.184.216.34", A.public_ipv4("93.184.216.34"))

    def peer(self):
        pair = A.planned("0123456789abcdef", "smoke")[0]
        manifest = {"schema_version": 1, "run_id": pair["pair_id"], "proxy_address": "10.101.4.134:23128", "dns_address": "10.101.4.134:21053", "ca_pem": self.ca, "targets": []}
        for scope in ("business", "calibration"):
            for name in ("alpha", "beta", "gamma", "delta", "health"):
                port = (28445 if name == "beta" else 28443)+(1000 if scope == "calibration" else 0)
                manifest["targets"].append({"name": name, "scope": scope, "condition": "direct_only" if name == "alpha" else "proxy_only" if name == "beta" else "both",
                    "url": f"https://{name}.{scope}.{pair['pair_id']}.targetlab.test:{port}"})
        manifest["native_health_url"] = f"https://health.business.{pair['pair_id']}.targetlab.test:28443/v1/health"
        raw = V.go_json(manifest)
        peer = {"pair_id": pair["pair_id"], "scenario": pair["scenario"], "block": pair["block"], "manifest_base64": A.ENCODE(raw), "manifest_sha256": V.sha(raw),
                "direct_ipv4": "93.184.216.34", "origin_ipv4": "10.101.4.134", "tls_leaf_sha256": "a"*64, "ca_sha256": V.pem_sha(self.ca)}
        return pair, peer, manifest

    def test_peer_keeps_original_manifest_and_allows_public_NAT_private_listener(self):
        pair, peer, manifest = self.peer()
        self.assertEqual(manifest, A.validate_peer(peer, pair))
        for error in ("pair_alias", "scope_alias", "wrong_condition", "wrong_CA", "local_public_claim", "loopback_control"):
            changed = copy.deepcopy(peer); body = copy.deepcopy(manifest)
            if error == "pair_alias": body["run_id"] = "f"*16
            elif error == "scope_alias": body["targets"][0]["url"] = body["targets"][0]["url"].replace(".business.", ".calibration.")
            elif error == "wrong_condition": body["targets"][0]["condition"] = "both"
            elif error == "wrong_CA": changed["ca_sha256"] = "f"*64
            elif error == "local_public_claim": changed["direct_ipv4"] = "10.101.4.134"
            elif error == "loopback_control": body["proxy_address"] = "127.0.0.1:23128"
            raw = V.go_json(body); changed["manifest_base64"] = A.ENCODE(raw); changed["manifest_sha256"] = V.sha(raw)
            with self.assertRaises(V.Rejected, msg=error): A.validate_peer(changed, pair)

    def test_legacy_yaml_bytes_stay_frozen_and_TLS_uses_only_original_https_ports(self):
        manifest = {"proxy_address": "93.184.216.34:34726", "dns_address": "93.184.216.34:34727",
                    "ca_pem": "owned-public-test-ca\n", "native_health_url": "https://health.business.0123456789abcdef.targetlab.test:34720/v1/health"}
        frozen = ("c6c92515bac2d2d67efe0f60579267bc5bd6e900f058f5b10eb2e5456937adbc",
                  "7052ea097bdf82282e0df9136786d445e4d3ef91038970d54b731834eb9a5f6b")
        for fallback in (False, True):
            old = A.expected_yaml(manifest, fallback)
            self.assertEqual(frozen[int(fallback)], V.sha(old))
            self.assertEqual(old, A.expected_yaml(manifest, fallback, tls_identity_evidence=False))
            self.assertNotIn(b"sniffer:", old)
        manifest["targets"] = [{"url": f"https://{name}.targetlab.test:{port}"} for name, port in
                               (("alpha", 34723), ("beta", 34725), ("health", 34723), ("calibration", 34724))]
        block = (b"sniffer:\n  enable: true\n  force-dns-mapping: true\n  parse-pure-ip: false\n"
                 b"  override-destination: false\n  sniff:\n    TLS:\n"
                 b"      ports: ['34723', '34724', '34725']\n      override-destination: false\n")
        for fallback in (False, True):
            body = A.expected_yaml(manifest, fallback, tls_identity_evidence=True)
            self.assertEqual(1, body.count(block))
            self.assertEqual(A.expected_yaml(manifest, fallback), body.replace(block, b"", 1))
            self.assertNotIn(b"QUIC", body); self.assertNotIn(b"HTTP:", body)
        for url in ("http://targetlab.test:34723", "https://targetlab.test", "https://targetlab.test:0", "https://targetlab.test:65536"):
            bad = dict(manifest, targets=[{"url": url}])
            self.reject("frozen_TLS_https_ports", lambda bad=bad: A.expected_yaml(bad, tls_identity_evidence=True))
        self.reject("frozen_TLS_https_ports", lambda: A.expected_yaml(dict(manifest, targets=[]), tls_identity_evidence=True))

    def test_only_exact_hash_bound_physical_v2_selects_TLS_oracle_not_report_claims(self):
        _, _, manifest = self.peer()
        def batch(physical):
            raw = V.go_json(physical, sort=True)
            return {"physical_extension_base64": A.ENCODE(raw), "physical_extension_sha256": V.sha(raw)}
        for physical, enabled in ((A.PHYSICAL, False), (A.PHYSICAL_V2, True)):
            frozen = batch(physical)
            self.assertIs(enabled, A.physical_tls_identity_evidence(frozen))
            for claim in (False, True, "true"):
                claimed = dict(frozen, tls_identity_evidence=claim)
                for fallback in (False, True):
                    self.assertEqual(A.expected_yaml(manifest, fallback, tls_identity_evidence=enabled),
                                     D.expected_yaml_for_batch(claimed, manifest, fallback))
        bad_contracts = [dict(A.PHYSICAL, tls_identity_evidence=False), dict(A.PHYSICAL, tls_identity_evidence=True),
                         dict(A.PHYSICAL_V2, schema_version=3), dict(A.PHYSICAL_V2, schema_version="2"),
                         dict(A.PHYSICAL_V2, kind=A.PHYSICAL["kind"]), dict(A.PHYSICAL_V2, arm_deadline_ms=180001),
                         dict(A.PHYSICAL_V2, paired_blocks=19), dict(A.PHYSICAL_V2, unknown=True)]
        for flag in (False, 1, "true", None):
            bad_contracts.append(dict(A.PHYSICAL_V2, tls_identity_evidence=flag))
        missing = dict(A.PHYSICAL_V2); missing.pop("tls_identity_evidence"); bad_contracts.append(missing)
        for bad in bad_contracts:
            self.reject("physical_transport_frozen_before_run", lambda bad=bad: D.expected_yaml_for_batch(batch(bad), manifest))
        wrong_hash = batch(A.PHYSICAL_V2); wrong_hash["physical_extension_sha256"] = "f"*64
        self.reject("physical_transport_frozen_before_run", lambda: D.expected_yaml_for_batch(wrong_hash, manifest))

    def test_prepare_requires_explicit_optin_and_keeps_v1_default_bytes(self):
        # Isolate extension generation from the separately covered peer/contract validation.
        contract, extension = b"synthetic pinned v1", b"synthetic pinned v2"
        with mock.patch.object(V, "V1_SHA", V.sha(contract)), mock.patch.object(V, "V2_SHA", V.sha(extension)), \
                mock.patch.object(A, "validate_batch", side_effect=V.json_bytes):
            args = ("0123456789abcdef", "smoke", [], contract, extension, b"app", b"test")
            original = A.prepare(*args)
            self.assertEqual(original, A.prepare(*args, tls_identity_evidence=False))
            new = A.prepare(*args, tls_identity_evidence=True)
            old_value, new_value = V.json_bytes(original), V.json_bytes(new)
            self.assertFalse(A.physical_tls_identity_evidence(old_value)); self.assertTrue(A.physical_tls_identity_evidence(new_value))
            for key in ("physical_extension_base64", "physical_extension_sha256"):
                old_value.pop(key); new_value.pop(key)
            self.assertEqual(old_value, new_value)
            for bad in (1, "true", None):
                self.reject("explicit_TLS_identity_boolean", lambda bad=bad: A.prepare(*args, tls_identity_evidence=bad))

    def body(self, proxy=False):
        pair, peer, _ = self.peer(); request_id = "req-"+"b"*32
        name = "beta" if proxy else "alpha"; port = 28445 if proxy else 28443
        payload = f"netpilot-targetlab-v1:{pair['pair_id']}:{name}:{request_id}\n"*64
        value = {"run_id": pair["pair_id"], "request_id": request_id, "target": name, "scope": "business", "egress": "CONTROLLED_PROXY" if proxy else "DIRECT"}
        if proxy: value["connection_id"] = "c"*32
        value.update(observed_peer="127.0.0.1:32001" if proxy else "203.1.1.2:42001", observed_local="127.0.0.1:28444" if proxy else "10.101.4.134:28443", payload=payload, payload_sha256=V.sha(payload))
        body = V.go_json(value)
        row = {"request_id": request_id, "target": name, "scope": "business", "authority": f"{name}.business.{pair['pair_id']}.targetlab.test:{port}",
            "complete": True, "outcome": "complete", "http_status": 200, "body_bytes": len(body), "content_length": len(body), "response_eof": True,
            "body_base64": A.ENCODE(body), "body_sha256": V.sha(body), "server_response": value, "tls_verified": True, "tls_leaf_sha256": peer["tls_leaf_sha256"],
            "worker_terminated": True, "plain_socket_closed": True, "business_retries": 0, "elapsed_ms": 10, "started_unix_ms": 1000, "ended_unix_ms": 1010}
        source = {"response": copy.deepcopy(value), "method": "GET", "body_bytes": len(body), "body_sha256": V.sha(body)}
        proxies = []
        if proxy:
            proxies.append({"connection_id": "c"*32, "authority": row["authority"], "scope": "business", "outcome": "connected", "observed_client": "203.1.1.2:42001",
                            "outbound_local": value["observed_peer"], "outbound_remote": value["observed_local"]})
        return row, peer, [source], proxies

    def test_native_target_join_uses_only_confirmed_TCP_sniff_identity(self):
        row, peer, _, _ = self.body()
        alpha = row["authority"].rsplit(":", 1)[0]
        beta = alpha.replace("alpha.", "beta.", 1)
        source = {"owner_epoch": "owned-epoch", "artifact_sha256": "a"*64}
        rule = {"fingerprint": "owned-rule", "native_epoch": 7, "rule_revision": "owned-rules", "proxy_revision": "owned-proxies"}
        metadata = {"type": "Tun", "network": "tcp", "sourcePort": 32001, "destinationPort": 28443,
                    "host": beta, "sniffHost": alpha, "routeTargetHostSource": "sniffed", "routeTargetHostConfidence": "observed",
                    "routeOriginalAdapter": "Review", "routeResolutionMode": "rule", "routeResolutionKind": "profile_fallback",
                    "routeRuleIndexKnown": True, "routeRuleSpace": "main", "routeRuleIndex": 0,
                    "routeRuleFingerprint": rule["fingerprint"], "routeAuthorityEpoch": rule["native_epoch"],
                    "routeAuthorityRuleRevision": rule["rule_revision"], "routeAuthorityProxyRevision": rule["proxy_revision"],
                    "routeTargetOriginalIP": peer["direct_ipv4"], "routeTargetDestinationIsFakeIP": False}
        row.update(application_local_port=32001, vpn_dns_process_unbound=True, vpn_dns_network_handle=5, vpn_dns_answers=[peer["direct_ipv4"]],
                   native_flow={"actual_native_owner": copy.deepcopy(source), "owner_source_base64": "synthetic-owner-source",
                                "connection": {"metadata": metadata, "start": "1970-01-01T00:00:01Z", "chains": ["DIRECT"]}})
        with mock.patch.object(D, "decode", return_value=source):
            # DNS Host beta cannot reject actual Native-confirmed TCP SNI alpha.
            D.native_flow(row, peer, [source], rule, self.protocol)
            for fault in ("unannotated", "explicit", "dns", "conflicted", "empty_confidence", "udp", "wrong_sniff",
                          "empty_sniff", "blank_sniff", "missing_sniff", "wrong_port", "wrong_owner"):
                changed = copy.deepcopy(row); current = changed["native_flow"]["connection"]["metadata"]
                if fault == "unannotated": current.pop("routeTargetHostSource"); current.pop("routeTargetHostConfidence")
                elif fault == "explicit": current["routeTargetHostSource"] = "explicit"
                elif fault == "dns": current["routeTargetHostSource"] = "dns"
                elif fault == "conflicted": current["routeTargetHostConfidence"] = "conflicted"
                elif fault == "empty_confidence": current["routeTargetHostConfidence"] = ""
                elif fault == "udp": current["network"] = "udp"
                elif fault == "wrong_sniff": current["sniffHost"] = beta
                elif fault == "empty_sniff": current["sniffHost"] = ""
                elif fault == "blank_sniff": current["sniffHost"] = " "
                elif fault == "missing_sniff": current.pop("sniffHost")
                elif fault == "wrong_port": current["destinationPort"] += 1
                elif fault == "wrong_owner": changed["native_flow"]["actual_native_owner"]["owner_epoch"] = "other-epoch"
                with self.subTest(fault=fault), self.assertRaises(V.Rejected):
                    D.native_flow(changed, peer, [source], rule, self.protocol)
            legacy = copy.deepcopy(row); current = legacy["native_flow"]["connection"]["metadata"]
            current.update(host=alpha, sniffHost=beta)
            current.pop("routeTargetHostSource"); current.pop("routeTargetHostConfidence")
            D.native_flow(legacy, peer, [source], rule, self.protocol)
        metadata["network"] = "udp"
        self.assertEqual(beta, D.native_observed_host(metadata))

    def test_actual_Android_body_proxy_socket_controls_use_physical_not_L2_addresses(self):
        for proxy in (False, True):
            fixture = self.body(proxy)
            self.assertEqual("CONTROLLED_PROXY" if proxy else "DIRECT", D.response(*fixture, set())["egress"])
            for error in ("missing_origin", "duplicate_origin", "wrong_hash", "partial", "replayed_client", "wrong_TLS", "worker_live")+( ("wrong_proxy",) if proxy else ("wrong_origin",)):
                row, peer, sources, proxies = copy.deepcopy(fixture); used = set()
                if error == "missing_origin": sources.clear()
                elif error == "duplicate_origin": sources.append(copy.deepcopy(sources[0]))
                elif error == "wrong_hash": sources[0]["body_sha256"] = "f"*64
                elif error == "partial": row["response_eof"] = False
                elif error == "replayed_client": used.add(row["request_id"])
                elif error == "wrong_TLS": row["tls_leaf_sha256"] = "f"*64
                elif error == "worker_live": row["worker_terminated"] = False
                elif error == "wrong_proxy": proxies[0]["outbound_remote"] = "127.0.0.1:9"
                elif error == "wrong_origin": peer["origin_ipv4"] = "10.101.4.135"
                with self.assertRaises(V.Rejected, msg=error): D.response(row, peer, sources, proxies, used)

    def test_wire_decodes_current_Android_bytes_and_rejects_wrong_correlation_or_deadline(self):
        request = {"protocol_version": 1, "schema_fingerprint": self.protocol.fingerprint, "request_id": "grant-cache-read:unit", "deadline_unix_ms": 100,
                   "execute": {"read_enhancement_grants": {"profile_id": "owned"}}}
        answer = {"protocol_version": 1, "schema_fingerprint": self.protocol.fingerprint, "request_id": request["request_id"], "completed_unix_ms": 99,
                  "execute": {"read_enhancement_grants": {"profile_id": "owned"}}}
        def encoded(q, a): return {"request_base64": A.ENCODE(EXISTING.encode_message(self.protocol, "RequestEnvelope", q)), "response_base64": A.ENCODE(EXISTING.encode_message(self.protocol, "ResponseEnvelope", a))}
        self.assertEqual("read_enhancement_grants", D.wire(encoded(request, answer), self.protocol, set())[0])
        changed = copy.deepcopy(answer); changed["request_id"] = "other"
        self.reject("wire_unique_correlation", lambda: D.wire(encoded(request, changed), self.protocol, set()))
        changed = copy.deepcopy(answer); changed["completed_unix_ms"] = 101
        self.reject("wire_success_before_original_deadline", lambda: D.wire(encoded(request, changed), self.protocol, set()))
        self.reject("wire_unique_correlation", lambda: D.wire(encoded(request, answer), self.protocol, {request["request_id"]}))
        wrong_request = dict(request, schema_fingerprint="sha256:" + V.HISTORICAL_AUTHORITY_SCHEMA_SHA)
        wrong_answer = dict(answer, schema_fingerprint="sha256:" + V.HISTORICAL_AUTHORITY_SCHEMA_SHA)
        self.reject("wire_exact_current_schema",
                    lambda: D.wire(encoded(wrong_request, wrong_answer), self.protocol, set()))

    def test_current_history_metadata_descriptor_rejects_previous_profile_settings_headers(self):
        current, previous = self.protocol.fingerprint, "sha256:" + PROFILE_SETTINGS_CAPTURE_SCHEMA_SHA
        self.assertNotEqual(current, previous)
        for request_schema, response_schema in ((previous, previous), (previous, current), (current, previous)):
            with self.subTest(request_schema=request_schema, response_schema=response_schema):
                request = {"protocol_version": 1, "schema_fingerprint": request_schema, "request_id": "old-schema:unit", "deadline_unix_ms": 100,
                           "execute": {"read_enhancement_grants": {"profile_id": "owned"}}}
                response = {"protocol_version": 1, "schema_fingerprint": response_schema, "request_id": request["request_id"], "completed_unix_ms": 99,
                            "execute": {"read_enhancement_grants": {"profile_id": "owned"}}}
                record = {"request_base64": A.ENCODE(EXISTING.encode_message(self.protocol, "RequestEnvelope", request)),
                          "response_base64": A.ENCODE(EXISTING.encode_message(self.protocol, "ResponseEnvelope", response))}
                self.reject("wire_exact_current_schema", lambda: D.wire(record, self.protocol, set()))

    def test_other_target_normalization_never_erases_counts_or_deadlines(self):
        entry = {"valid_until_unix_ms": 5000, "paths": [{"summary": {"failure_count": 1}}], "transfer": {"current": {"source_current": True, "observed_at_unix_ms": 100}}}
        read_later = copy.deepcopy(entry); read_later["transfer"]["current"]["observed_at_unix_ms"] = 200
        self.assertEqual(D.normalized_facts(entry), D.normalized_facts(read_later))
        for change in ("expiry", "counter", "current"):
            altered = copy.deepcopy(read_later)
            if change == "expiry": altered["valid_until_unix_ms"] += 1
            elif change == "counter": altered["paths"][0]["summary"]["failure_count"] += 1
            else: altered["transfer"]["current"]["source_current"] = False
            self.assertNotEqual(D.normalized_facts(entry), D.normalized_facts(altered))

    def source_fixture(self):
        h = lambda n: "sha256:"+str(n)*64
        source = {"owner_epoch": "rm1:"+"a"*32+":1", "artifact_sha256": h(1), "profile_id": "owned"}
        network = {"android_network_generation": 10, "revision": 20, "dns_epoch": 30, "route_epoch": 40}
        dns = {"dns_context_id": "dns-network-v1:10:20:dns:30"}
        installed = {"network_context_id": "opaque-real-Core-network", "native_epoch": 50, "rule_revision": h(2), "proxy_revision": h(3), "valid_until_unix_ms": 4000}
        g = {"review": {"configuration_revision": h(4), "scope_sha256": h(5)}, "choices": {"catalog_identity_sha256": h(6)},
             "record": {"record_id": "owned-record", "identity_sha256": h(7), "created_at_unix_ms": 500},
             "rule": {"rule_space": "main", "rule_fingerprint": h(8)}}
        binding = {"configuration_revision": h(4), "catalog_identity_sha256": h(6), "record_sha256": h(7), "scope_sha256": h(5),
                   "rule_space": "main", "rule_fingerprint": h(8), "original_adapter": "Review", "network_context_id": installed["network_context_id"],
                   "dns_context_id": dns["dns_context_id"], "publication": {"owner_epoch": source["owner_epoch"], "artifact_sha256": h(1), "native_epoch": 50, "rule_revision": h(2), "proxy_revision": h(3)}}
        entry = {"record_id": "owned-record", "source": binding, "observed_at_unix_ms": 900, "valid_until_unix_ms": 4000,
                 "paths": [{"retained_event_count": 1}], "transfer": {"created_at_unix_ms": 900, "valid_until_unix_ms": 4000, "current": {"source_current": True, "permission_current": True,
                     "receipt_custody_current": False, "observed_at_unix_ms": 1000}}}
        return entry, g, (source, network, dns, {}, {}), installed, 1000

    def test_later_original_adoption_retention_is_not_an_extended_sample_TTL(self):
        entry, grant, context, installed, _ = self.source_fixture()
        entry.update(observed_at_unix_ms=1000, valid_until_unix_ms=302567)
        entry["transfer"].update(created_at_unix_ms=500, valid_until_unix_ms=300500,
                                 adoptions=[{"attempt_id": "native-scoped-tcp-v1:3", "stage": "transport_closed", "observed_at_unix_ms": 2567}])
        installed["valid_until_unix_ms"] = 10000
        entry["transfer"]["current"]["observed_at_unix_ms"] = 3000
        D.source_entry(entry, grant, context, installed, 3000)
        self.assertEqual(301567, entry["valid_until_unix_ms"] - entry["observed_at_unix_ms"])
        self.assertEqual(302567, entry["transfer"]["adoptions"][0]["observed_at_unix_ms"] + 300000)
        for change in ("expired_transfer", "future_adoption", "unexplained_extension", "transfer_TTL", "false_current", "future_snapshot", "expired_scope"):
            with self.subTest(change=change):
                altered, source_scope = copy.deepcopy(entry), copy.deepcopy(installed)
                if change == "expired_transfer": altered["transfer"]["valid_until_unix_ms"] = 3000
                elif change == "future_adoption": altered["transfer"]["adoptions"][0]["observed_at_unix_ms"] = 3001
                elif change == "unexplained_extension": altered["valid_until_unix_ms"] += 1
                elif change == "transfer_TTL": altered["transfer"]["valid_until_unix_ms"] = 300501
                elif change == "false_current": altered["transfer"]["current"]["permission_current"] = False
                elif change == "future_snapshot": altered["observed_at_unix_ms"] = 3001
                else: source_scope["valid_until_unix_ms"] = 3000
                with self.assertRaises(V.Rejected): D.source_entry(altered, grant, context, source_scope, 3000)

    def test_retention_requires_original_finite_contributors_and_does_not_renew_on_read(self):
        entry, grant, context, installed, when = self.source_fixture()
        entry["valid_until_unix_ms"] = entry["observed_at_unix_ms"] + 300000
        D.source_entry(entry, grant, context, installed, when)
        old_until = entry["valid_until_unix_ms"]
        entry["transfer"]["current"]["observed_at_unix_ms"] = when + 1
        D.source_entry(entry, grant, context, installed, when + 1)
        self.assertEqual(old_until, entry["valid_until_unix_ms"])
        entry["valid_until_unix_ms"] += 1
        with self.assertRaises(V.Rejected): D.source_entry(entry, grant, context, installed, when + 1)

    def test_source_scope_owner_network_and_deadlines_are_independent_failures(self):
        good = self.source_fixture(); D.source_entry(*good)
        # An existing indefinite grant is valid. Only its explicit live source
        # lease and evidence deadlines are finite; no TTL is fabricated.
        for error in ("scope", "catalog", "owner", "artifact", "native", "configuration", "network", "DNS", "permission", "source", "expired_sample", "expired_grant", "expired_source", "missing_current"):
            entry, grant, context, installed, when = copy.deepcopy(good)
            if error in ("scope", "catalog", "configuration", "network", "DNS"):
                name = {"scope": "scope_sha256", "catalog": "catalog_identity_sha256", "configuration": "configuration_revision", "network": "network_context_id", "DNS": "dns_context_id"}[error]
                entry["source"][name] = "different"
            elif error in ("owner", "artifact", "native"):
                name = {"owner": "owner_epoch", "artifact": "artifact_sha256", "native": "native_epoch"}[error]
                entry["source"]["publication"][name] = 51 if error == "native" else "different"
            elif error in ("permission", "source"):
                entry["transfer"]["current"][error+"_current"] = False
            elif error == "expired_sample": entry["valid_until_unix_ms"] = when
            elif error == "expired_grant": grant["record"]["expires_at_unix_ms"] = when
            elif error == "expired_source": installed["valid_until_unix_ms"] = when
            else: entry["transfer"]["current"].pop("source_current")
            with self.assertRaises(V.Rejected, msg=error): D.source_entry(entry, grant, context, installed, when)

    def test_unclosed_peer_cannot_supply_final_receipts_and_health_has_exact_arm(self):
        pair, peer, _ = self.peer(); batch = {"global_run_id": "0123456789abcdef", "pairs": [peer]}
        cleanup = {"pair_id": pair["pair_id"], "cleanup_known": True, "stdin_reader_terminated": True, "elapsed_ms": 1, "resources": {"close_requested": True, "close_completed": True, "active_connections": 0}}
        result = V.json_bytes(A.raw_bundle(batch, pair["pair_id"], b"[]", b"[]", cleanup_raw=V.go_json(cleanup)))
        self.assertEqual([], result["source_receipts"])
        for error in ("open", "unknown", "active"):
            changed = copy.deepcopy(cleanup)
            if error == "open": changed["cleanup_known"] = False
            elif error == "unknown": changed["resources"]["close_completed"] = False
            else: changed["resources"]["active_connections"] = 1
            self.reject("actual_peer_closed_zero", lambda: A.raw_bundle(batch, pair["pair_id"], b"[]", b"[]", cleanup_raw=V.go_json(changed)))
        self.reject("exact_native_fallback_arm", lambda: A.raw_bundle(batch, pair["pair_id"], b"[]", b"[]", arm_run="f"*16))

    def scoped_page_fixture(self, pending=True):
        entry, grant, context, installed, when = self.source_fixture()
        source, network, dns, _, _ = context
        installed.update(installed=True, current=True, scope_count=1, owner_epoch=source["owner_epoch"],
                         loaded_artifact_sha256=source["artifact_sha256"], network_generation=network["revision"],
                         **{key: value for key, value in network.items() if key != "revision"})
        target = {"kind": "domain", "value": "alpha.test", "port": 443, "protocol": "tcp", "family": "any"}
        entry["target"] = target
        entry["transfer"]["adoptions"] = [
            {"attempt_id": "failed", "stage": "adapter_error", "observed_at_unix_ms": 920},
            {"attempt_id": "closed", "stage": "transport_closed", "observed_at_unix_ms": 940,
             "adapter_chain": ["DIRECT"], "upload_bytes": 1, "download_bytes": 64, "candidate_identity": "direct",
             "selection": {"actual_attempt_lane": "ordered_prebusiness_fallback"}}]
        encode = lambda name, value: A.ENCODE(EXISTING.encode_message(self.protocol, name, value))
        arm = {"fixture_profile_id": "owned", "installed_scoped_base64": encode("ScopedEnhancementExecutionStatus", installed),
               "rows": [{"authority": "alpha.test:443", "cell": {"target": "A", "phase": "cold"},
                         "started_unix_ms": 900, "ended_unix_ms": 950, "body_bytes": 64,
                         "scoped_learning": {"entry_base64": encode("RuntimeEnhancementTargetCacheEntry", entry),
                                             "terminal_attempt_id": "closed", "failed_attempts": 1}}],
               "cache_page_exchanges": []}
        def append_page(value, ordinal, *, other=None, snapshot=1000):
            page = {"profile_id": "owned", "selected_target": target, "complete": True, "total_entries": 1, "next_offset": 1,
                    "entries": [value], "snapshot_id": "snapshot-"+str(ordinal), "cache_revision": "cache", "read_revision": "read", "snapshot_unix_ms": snapshot}
            page["selected_target"] = value["target"]
            request = {"protocol_version": 1, "schema_fingerprint": self.protocol.fingerprint, "request_id": "page-"+str(ordinal), "deadline_unix_ms": snapshot+100,
                       "execute": {"read_runtime_enhancement_target_cache": {"first": {"profile_id": "owned", "target": value["target"], "page_size": 2}}}}
            answer = {"protocol_version": 1, "schema_fingerprint": self.protocol.fingerprint, "request_id": request["request_id"], "completed_unix_ms": snapshot+1,
                      "execute": {"read_runtime_enhancement_target_cache": page}}
            record = {"request_base64": encode("RequestEnvelope", request), "response_base64": encode("ResponseEnvelope", answer)}
            if other is not None: record["other_target"] = other
            arm["cache_page_exchanges"].append(record)
        if pending:
            unknown = copy.deepcopy(entry)
            for name in ("source_current", "permission_current", "receipt_custody_current"):
                unknown["transfer"]["current"].pop(name)
            append_page(unknown, 1)
        append_page(entry, 2)
        return arm, grant, context, append_page

    def test_pending_original_page_then_one_fresh_known_page_can_credit(self):
        arm, grant, context, _ = self.scoped_page_fixture()
        original_pages = copy.deepcopy(arm["cache_page_exchanges"])
        D.scoped_rows(arm, grant, context, self.protocol, set())
        self.assertEqual(original_pages, arm["cache_page_exchanges"])

    def test_unknown_pages_never_credit_or_supply_missing_selected_fields(self):
        for change in ("only_unknown", "select_unknown", "splice_two_unknowns", "forged_selected_entry"):
            arm, grant, context, append = self.scoped_page_fixture()
            decode_page = lambda x: D.decode(self.protocol, "ResponseEnvelope", x["response_base64"])["execute"]["read_runtime_enhancement_target_cache"]["entries"][0]
            unknown = decode_page(arm["cache_page_exchanges"][0])
            if change == "only_unknown": arm["cache_page_exchanges"].pop()
            elif change == "select_unknown":
                arm["rows"][0]["scoped_learning"]["entry_base64"] = A.ENCODE(EXISTING.encode_message(self.protocol, "RuntimeEnhancementTargetCacheEntry", unknown))
            elif change == "splice_two_unknowns":
                selected = decode_page(arm["cache_page_exchanges"][1]); arm["cache_page_exchanges"].clear()
                left = copy.deepcopy(selected); left["transfer"]["current"].pop("source_current")
                right = copy.deepcopy(selected); right["transfer"]["current"].pop("permission_current")
                append(left, 3); append(right, 4)
            else:
                selected = decode_page(arm["cache_page_exchanges"][1]); selected["transfer"]["adoptions"][1]["download_bytes"] += 1
                arm["rows"][0]["scoped_learning"]["entry_base64"] = A.ENCODE(EXISTING.encode_message(self.protocol, "RuntimeEnhancementTargetCacheEntry", selected))
            with self.assertRaises(V.Rejected, msg=change): D.scoped_rows(arm, grant, context, self.protocol, set())

    def test_pending_page_still_rejects_false_identity_changes_and_expiry(self):
        base = self.source_fixture()
        for change in ("source_false", "permission_false", "nonboolean", "record_id", "record_sha256", "scope_sha256", "configuration_revision",
                       "catalog_identity_sha256", "rule_space", "binding_ordinal", "rule_fingerprint", "original_adapter", "network_context_id", "dns_context_id",
                       "owner_epoch", "artifact_sha256", "native_epoch", "rule_revision", "proxy_revision", "entry_expiry", "transfer_expiry", "grant_expiry", "source_expiry"):
            entry, grant, context, installed, when = copy.deepcopy(base)
            current = entry["transfer"]["current"]; current.pop("source_current")
            if change == "source_false": current["source_current"] = False
            elif change == "permission_false": current["permission_current"] = False
            elif change == "nonboolean": current["source_current"] = 1
            elif change == "record_id": entry["record_id"] = "different"
            elif change in ("entry_expiry", "transfer_expiry"):
                (entry if change == "entry_expiry" else entry["transfer"])["valid_until_unix_ms"] = when
            elif change == "grant_expiry": grant["record"]["expires_at_unix_ms"] = when
            elif change == "source_expiry": installed["valid_until_unix_ms"] = when
            elif change in entry["source"]["publication"]: entry["source"]["publication"][change] = "different"
            else: entry["source"][change] = "different"
            with self.assertRaises(V.Rejected, msg=change): D.source_entry(entry, grant, context, installed, when, allow_pending=True)

    def other_target_pending_fixture(self, variant="one_known", *, next_business=False):
        arm, grant, context, append = self.scoped_page_fixture(pending=False)
        encode = lambda name, value: A.ENCODE(EXISTING.encode_message(self.protocol, name, value))
        old = D.decode(self.protocol, "RuntimeEnhancementTargetCacheEntry", arm["rows"][0]["scoped_learning"]["entry_base64"])
        other_row = copy.deepcopy(arm["rows"][0]); other_row.update(authority="beta.test:443", cell={"target": "B", "phase": "cold"}, started_unix_ms=1000, ended_unix_ms=1050)
        entry = copy.deepcopy(old); entry["target"]["value"] = "beta.test"
        entry["transfer"]["current"]["observed_at_unix_ms"] = 1100
        closed = entry["transfer"]["adoptions"][1]; closed.update(attempt_id="beta-closed", observed_at_unix_ms=1040, adapter_chain=["controlled-proxy"])
        entry["transfer"]["adoptions"] = [closed]
        other_row["scoped_learning"].update(entry_base64=encode("RuntimeEnhancementTargetCacheEntry", entry), terminal_attempt_id="beta-closed", failed_attempts=0)
        arm["rows"].append(other_row); append(entry, 3, snapshot=1100)
        pending = copy.deepcopy(old); pending["transfer"]["current"] = {"observed_at_unix_ms": 1100}
        append(pending, 4, other="A", snapshot=1100)
        known = copy.deepcopy(old); known["transfer"]["current"]["observed_at_unix_ms"] = 1100
        if variant == "changed_facts": known["paths"][0]["retained_event_count"] += 1
        if variant not in ("unknown_only", "future_only"): append(known, 5, other="A", snapshot=1100)
        if variant == "two_known": append(known, 6, other="A", snapshot=1100)
        if next_business:
            if variant in ("response_at_next", "response_after_next"):
                record = arm["cache_page_exchanges"][-1]
                request = D.decode(self.protocol, "RequestEnvelope", record["request_base64"])
                answer = D.decode(self.protocol, "ResponseEnvelope", record["response_base64"])
                request["deadline_unix_ms"] = 1300
                answer["completed_unix_ms"] = 1200 if variant == "response_at_next" else 1201
                record.update(request_base64=encode("RequestEnvelope", request), response_base64=encode("ResponseEnvelope", answer))
            # Genuine later warm-A learning updates A inside cold-B's old8s window.
            warm = copy.deepcopy(old); warm["paths"][0]["retained_event_count"] += 1
            warm["transfer"]["current"]["observed_at_unix_ms"] = 1300
            terminal = copy.deepcopy(old["transfer"]["adoptions"][1])
            terminal.update(attempt_id="warm-A-closed", observed_at_unix_ms=1240,
                            selection={"actual_attempt_lane": "rank_selected", "rank_basis": "highest_weighted_score", "selected_candidate_identity": "direct"})
            warm["transfer"]["adoptions"].append(terminal)
            warm_row = copy.deepcopy(arm["rows"][0])
            warm_row.update(cell={"target": "A", "phase": "warm"}, started_unix_ms=1200, ended_unix_ms=1250)
            warm_row["scoped_learning"].update(entry_base64=encode("RuntimeEnhancementTargetCacheEntry", warm), terminal_attempt_id="warm-A-closed", failed_attempts=0)
            arm["rows"].append(warm_row); append(warm, 7, snapshot=1300)
            future_A = copy.deepcopy(warm); future_A["transfer"]["current"]["observed_at_unix_ms"] = 1350
            append(future_A, 8, other="A", snapshot=1350)
            unchanged_B = copy.deepcopy(entry); unchanged_B["transfer"]["current"]["observed_at_unix_ms"] = 1350
            append(unchanged_B, 9, other="B", snapshot=1350)
        return arm, grant, context

    def test_other_target_pending_page_then_one_whole_known_page_preserves_facts(self):
        arm, grant, context = self.other_target_pending_fixture()
        before = copy.deepcopy(arm["cache_page_exchanges"])
        D.scoped_rows(arm, grant, context, self.protocol, set())
        self.assertEqual(before, arm["cache_page_exchanges"])

    def test_other_target_unknown_only_multiple_known_or_changed_facts_fail(self):
        for variant in ("unknown_only", "two_known", "changed_facts"):
            arm, grant, context = self.other_target_pending_fixture(variant)
            with self.assertRaisesRegex(V.Rejected, "E3_other_target_counters_priors_deadlines_source_unchanged", msg=variant):
                D.scoped_rows(arm, grant, context, self.protocol, set())

    def test_other_target_later_business_update_does_not_reenter_prior_row(self):
        for variant in ("one_known", "response_at_next"):
            with self.subTest(variant=variant):
                arm, grant, context = self.other_target_pending_fixture(variant, next_business=True)
                before = copy.deepcopy(arm)
                D.scoped_rows(arm, grant, context, self.protocol, set())
                self.assertEqual(before, arm)

    def test_other_target_causal_boundary_keeps_missing_duplicate_and_changed_facts_strict(self):
        for variant in ("future_only", "response_after_next", "two_known", "changed_facts"):
            with self.subTest(variant=variant):
                arm, grant, context = self.other_target_pending_fixture(variant, next_business=True)
                with self.assertRaisesRegex(V.Rejected, "E3_other_target_counters_priors_deadlines_source_unchanged"):
                    D.scoped_rows(arm, grant, context, self.protocol, set())

    def causal_health_fixture(self):
        pair, peer, manifest = self.peer(); global_run = "0123456789abcdef"
        run = A.arm_id(global_run, pair["pair_id"], "native_fallback")
        sources = []; proxies = []
        for index, proxy in enumerate((False, True)):
            _, _, original, connected = self.body(proxy)
            receipt = original[0]; value = receipt["response"]; request_id = "health-"+str(index+1)*32
            payload = f"netpilot-targetlab-v1:{pair['pair_id']}:health:{request_id}\n"*64
            value.update(target="health", scope="health_check", request_id=request_id, payload=payload, payload_sha256=V.sha(payload))
            if proxy:
                connected[0]["authority"] = manifest["native_health_url"].split("https://")[1].split("/")[0]
                proxies += connected
            body = V.go_json(value)
            receipt.update(method="HEAD", body_bytes=len(body), body_sha256=V.sha(body), time="2045-01-01T00:00:00Z")
            sources.append(receipt)
        # A native_fallback arm need not be first: earlier arms' ordinary rows
        # remain in the snapshot and cannot be filtered away for acceptance.
        sources.insert(0, self.body(False)[2][0])
        resources = {"close_requested": False, "close_completed": False, "active_connections": 0}
        common = {"schema_version": 1, "pair_id": pair["pair_id"], "manifest_sha256": peer["manifest_sha256"], "resources": resources}
        baseline = {**common, "snapshot_name": "baseline-"+pair["pair_id"], "source_receipts": [], "proxy_receipts": []}
        after = {**common, "snapshot_name": "health-"+run+"-1", "source_receipts": sources, "proxy_receipts": proxies}
        awaiting = {"run_id": run, "global_run_id": global_run, "pair_id": pair["pair_id"], "arm": "native_fallback",
                    "manifest_sha256": peer["manifest_sha256"], "checkpoint": "awaiting_owned_native_health_receipt_snapshot_before_business",
                    "rows": [{"request_id": "req-"+"d"*32, "outcome": "not_started", "complete": False}]}
        for key in ("fixture_profile_id", "fixture_content_sha256", "actual_session_base64", "actual_artifact_base64", "actual_source_base64"):
            awaiting[key] = "original-"+key
        envelope = V.json_bytes(A.raw_bundle({"global_run_id": global_run, "pairs": [peer]}, pair["pair_id"], V.go_json(sources), V.go_json(proxies), arm_run=run))
        envelope["causal_health"] = {"schema_version": 1, "producer_process": {"pid": 37, "start_ticks": 51, "boot_id": "original-boot"}}
        for name, value in (("baseline_snapshot", baseline), ("pre_business_snapshot", after), ("awaiting_checkpoint", awaiting)):
            raw = V.go_json(value); envelope["causal_health"].update({name+"_base64": A.ENCODE(raw), name+"_sha256": V.sha(raw)})
        return envelope, global_run, pair["pair_id"], run, peer, manifest

    def test_native_health_uses_original_causal_snapshots_even_when_peer_clock_is_far_away(self):
        envelope, global_run, pair, run, peer, manifest = self.causal_health_fixture()
        D.causal_health(envelope, global_run, pair, run, peer["manifest_sha256"])
        receipts = [s for s in envelope["source_receipts"] if s["response"].get("scope") == "health_check"]
        arm = {"started_unix_ms": 1000, "rows": [{"started_unix_ms": 2000, "started_elapsed_ms": 110}],
               "native_health_before_business": {"source_receipts": receipts, "verified_before_elapsed_ms": 100}}
        D.health(arm, peer, manifest, envelope["source_receipts"], envelope["proxy_receipts"])
        receipts[0]["time"] = "1990-01-01T00:00:00Z"
        D.health(arm, peer, manifest, envelope["source_receipts"], envelope["proxy_receipts"])
        arm["native_health_before_business"]["verified_before_elapsed_ms"] = 111
        self.reject("same_device_monotonic", lambda: D.health(arm, peer, manifest, envelope["source_receipts"], envelope["proxy_receipts"]))

    def test_native_health_causal_proof_rejects_stale_dirty_replaced_and_early_business_evidence(self):
        for error in ("dirty_baseline", "replaced_after", "stale_arm", "business_started", "early_business", "extra_health", "hash_changed"):
            envelope, global_run, pair, run, peer, _ = self.causal_health_fixture(); proof = envelope["causal_health"]
            name = "baseline_snapshot" if error == "dirty_baseline" else "awaiting_checkpoint" if error in ("stale_arm", "business_started") else "pre_business_snapshot"
            value = V.json_bytes(V.b64(proof[name+"_base64"]))
            if error == "dirty_baseline": value["source_receipts"] = [envelope["source_receipts"][0]]
            elif error == "replaced_after": value["source_receipts"][0]["method"] = "HEAD"
            elif error == "stale_arm": value["run_id"] = "f"*16
            elif error == "business_started": value["rows"][0].update(outcome="complete", complete=True)
            elif error == "early_business":
                extra = copy.deepcopy(value["source_receipts"][0]); extra["response"]["request_id"] = "req-"+"d"*32
                value["source_receipts"].append(extra); envelope["source_receipts"] = copy.deepcopy(value["source_receipts"])
            elif error == "extra_health":
                extra = copy.deepcopy(value["source_receipts"][-1]); extra["response"]["request_id"] = "health-"+"e"*32
                value["source_receipts"].append(extra); envelope["source_receipts"] = copy.deepcopy(value["source_receipts"])
            raw = V.go_json(value); proof[name+"_base64"] = A.ENCODE(raw); proof[name+"_sha256"] = V.sha(raw)
            if error == "hash_changed": proof[name+"_sha256"] = "f"*64
            with self.assertRaises(V.Rejected, msg=error): D.causal_health(envelope, global_run, pair, run, peer["manifest_sha256"])

    def test_final_native_health_must_keep_the_exact_pre_business_original_rows(self):
        envelope, _, _, _, peer, manifest = self.causal_health_fixture()
        receipts = [s for s in envelope["source_receipts"] if s["response"].get("scope") == "health_check"]
        arm = {"rows": [{"started_elapsed_ms": 110}], "native_health_before_business": {"source_receipts": receipts, "verified_before_elapsed_ms": 100}}
        changed = copy.deepcopy(envelope["source_receipts"]); changed[-1]["time"] = "2046-01-01T00:00:00Z"
        self.reject("actual_two_path_native_health", lambda: D.health(arm, peer, manifest, changed, envelope["proxy_receipts"]))

    def later_native_health_fixture(self, proxy):
        envelope, global_run, pair, run, peer, manifest = self.causal_health_fixture()
        receipts = [s for s in envelope["source_receipts"] if s["response"]["scope"] == "health_check"]
        arm = {"rows": [{"started_elapsed_ms": 110}], "native_health_before_business": {
            "source_receipts": copy.deepcopy(receipts), "verified_before_elapsed_ms": 100}}
        extra = copy.deepcopy(receipts[int(proxy)]); value = extra["response"]
        request_id = "health-"+"e"*32
        payload = f"netpilot-targetlab-v1:{pair}:health:{request_id}\n"*64
        value.update(request_id=request_id, payload=payload, payload_sha256=V.sha(payload))
        proxies = copy.deepcopy(envelope["proxy_receipts"])
        if proxy:
            connected = copy.deepcopy(proxies[0]); connected["connection_id"] = value["connection_id"] = "f"*32
            proxies.append(connected)
        keys = ["run_id", "request_id", "target", "scope", "egress"]+(["connection_id"] if proxy else [])+[
            "observed_peer", "observed_local", "payload", "payload_sha256"]
        body = V.go_json({key: value[key] for key in keys})
        extra.update(body_bytes=len(body), body_sha256=V.sha(body), time="2045-01-01T00:00:01Z")
        return envelope, global_run, pair, run, peer, manifest, arm, envelope["source_receipts"]+[extra], proxies

    def test_later_native_HEAD_checks_keep_exact_prebusiness_proof_and_all_origin_cost_rows(self):
        for proxy in (False, True):
            envelope, global_run, pair, run, peer, manifest, arm, sources, proxies = self.later_native_health_fixture(proxy)
            _, before, _ = D.causal_health(envelope, global_run, pair, run, peer["manifest_sha256"])
            D.health_snapshot_in_final(before, sources, proxies)
            D.health(arm, peer, manifest, sources, proxies)
            D.origin_requests(sources, {sources[0]["response"]["request_id"]})
            self.assertEqual(3, len([s for s in sources if s["response"]["scope"] == "health_check"]))
            self.assertEqual(2 if proxy else 1, len(proxies))

    def test_later_health_does_not_exempt_missing_forged_reordered_or_wrong_socket_evidence(self):
        for error in ("missing_before", "replaced_before", "reordered_before", "proxy_before_changed", "later_hash",
                      "later_egress", "later_socket", "later_target", "duplicate_ID", "later_GET", "business_as_health"):
            envelope, _, _, _, peer, manifest, arm, sources, proxies = self.later_native_health_fixture(True)
            before = V.json_bytes(V.b64(envelope["causal_health"]["pre_business_snapshot_base64"]))
            if error == "missing_before": del sources[1]
            elif error == "replaced_before": sources[1]["body_sha256"] = "0"*64
            elif error == "reordered_before": sources[1], sources[2] = sources[2], sources[1]
            elif error == "proxy_before_changed": proxies[0]["outbound_local"] = "127.0.0.1:1"
            elif error == "later_hash": sources[-1]["body_sha256"] = "0"*64
            elif error == "later_egress": sources[-1]["response"]["egress"] = "DIRECT"
            elif error == "later_socket": proxies[-1]["outbound_remote"] = "127.0.0.1:1"
            elif error == "later_target": sources[-1]["response"]["target"] = "alpha"
            elif error == "duplicate_ID": sources.append(copy.deepcopy(sources[-1]))
            elif error == "later_GET": sources[-1]["method"] = "GET"
            elif error == "business_as_health":
                sources[-1] = copy.deepcopy(sources[0]); sources[-1]["response"].update(scope="health_check", request_id="health-"+"e"*32)
            with self.assertRaises(V.Rejected, msg=error):
                D.health_snapshot_in_final(before, sources, proxies)
                D.health(arm, peer, manifest, sources, proxies)

    def test_later_health_never_exempts_unknown_or_replayed_business_origins(self):
        for error in ("unknown", "replayed"):
            _, _, _, _, peer, manifest, arm, sources, proxies = self.later_native_health_fixture(False)
            extra = copy.deepcopy(sources[0])
            if error == "unknown": extra["response"]["request_id"] = "req-"+"e"*32
            sources.append(extra)
            D.health(arm, peer, manifest, sources, proxies)
            self.reject("no_extra_replayed_origin_business_or_calibration", lambda: D.origin_requests(
                sources, {sources[0]["response"]["request_id"]}))

    def test_private_staging_is_fresh_atomic_quoted_and_readback_checked(self):
        with tempfile.TemporaryDirectory() as temporary:
            adb = Path(temporary)/"adb"; adb.write_bytes(b"mock only")
            class Mock(A.DeviceFiles):
                def __init__(self): super().__init__(adb, "owned-device"); self.calls = []; self.body = b"{}"
                def call(self, tail, *, body=None): self.calls.append((tail, body)); return self.body if tail[0] == "exec-out" else b""
            device = Mock(); result = device.stage("a"*16, "health/"+"b"*16, b"{}")
            self.assertTrue(result["readback_equal"])
            self.assertIn("mv files/fair20/", device.calls[1][0][-1]); self.assertIn(".hash-pending", device.calls[1][0][-1])
            self.assertEqual(["shell", "-T"], device.calls[0][0][:2]); self.assertIn("sh -ec '", device.calls[0][0][-1])
            self.reject("exact_private_stage_path", lambda: device.stage("a"*16, "../../user", b"{}"))
            self.reject("global_run_identity", lambda: device.stage("bad;echo leak", "batch", b"{}"))

    def test_new_audit_output_never_overwrites_original_failure(self):
        with tempfile.TemporaryDirectory() as temporary:
            path = Path(temporary)/"original-failure.json"; path.write_bytes(b'{"formal_proof":false}')
            self.reject("fresh_output_required", lambda: A.write_new(path, b'{"formal_proof":true}'))
            self.assertEqual(b'{"formal_proof":false}', path.read_bytes())

    def test_wait_distribution_keeps_original_failures_in_the_denominator(self):
        rows = [{"cell": {"scenario": "E1", "arm": "original_yaml", "phase": "cold", "target": "A"},
                 "complete": index == 0, "elapsed_ms": elapsed} for index, elapsed in enumerate((1, 5, 15000))]
        value = D.measurements(rows)["E1/original_yaml/cold/A"]
        self.assertEqual((3, 1, 2), (value["scheduled"], value["complete"], value["failed"]))
        self.assertEqual(5, value["all_scheduled_wait_p50_ms"])
        self.assertEqual(15000, value["all_scheduled_wait_p95_ms"])
        self.assertIsNone(value["accepted_scoped_failed_attempts"])

    def test_existing_one_test_oracle_allows_repeated_identity_but_rejects_skip_and_stale(self):
        with tempfile.TemporaryDirectory() as temporary:
            directory = Path(temporary)
            marker = directory/"instrumentation-start.marker"; marker.write_bytes(b"owned start")
            identity = f"INSTRUMENTATION_STATUS: class={D.CLASS}\nINSTRUMENTATION_STATUS: test={D.TEST}\nINSTRUMENTATION_STATUS: numtests=1\n"
            body = identity+"INSTRUMENTATION_STATUS_CODE: 1\n"+identity+"INSTRUMENTATION_STATUS_CODE: 0\nOK (1 test)\nINSTRUMENTATION_CODE: -1\n"
            output = directory/"instrumentation.txt"; output.write_text(body)
            os.utime(marker, ns=(1000, 1000)); os.utime(output, ns=(2000, 2000))
            D.instrumentation_verdict(directory)
            output.write_text(body.replace("INSTRUMENTATION_STATUS_CODE: 0", "INSTRUMENTATION_STATUS_CODE: -3")); os.utime(output, ns=(2000, 2000))
            self.reject("original_one_test", lambda: D.instrumentation_verdict(directory))
            output.write_text(body); os.utime(output, ns=(500, 500))
            self.reject("original_one_test", lambda: D.instrumentation_verdict(directory))



class P10OwnedDestinationOverrideControls(unittest.TestCase):
    def manifest(self):
        run = "0123456789abcdef"
        return {"run_id": run, "proxy_address": "93.184.216.34:34726", "dns_address": "93.184.216.34:34727",
                "ca_pem": "owned-public-test-ca\n", "native_health_url": f"https://health.business.{run}.targetlab.test:34720/v1/health",
                "targets": [{"url": f"https://alpha.business.{run}.targetlab.test:34720"},
                            {"url": f"https://beta.calibration.{run}.targetlab.test:34723"}],
                "download_targets": [{"name": name, "scope": "business",
                                      "url": f"https://{name}.business.{run}.targetlab.test:{port}"}
                                     for name, port in (("download", 34720), ("download-proxy-only", 34722))]}

    def test_original_fixture_defaults_and_frozen_yaml_remain_unchanged(self):
        manifest = self.manifest()
        frozen = ("c6c92515bac2d2d67efe0f60579267bc5bd6e900f058f5b10eb2e5456937adbc",
                  "7052ea097bdf82282e0df9136786d445e4d3ef91038970d54b731834eb9a5f6b")
        for fallback in (False, True):
            original = A.expected_yaml(manifest, fallback)
            self.assertEqual(V.sha(original), frozen[int(fallback)])
            self.assertEqual(original, A.expected_yaml(manifest, fallback, tls_override_destination=False))
            self.assertNotIn(b"sniffer:", original)
            sniffed = A.expected_yaml(manifest, fallback, tls_identity_evidence=True)
            self.assertEqual(sniffed.count(b"override-destination: false"), 2)
            self.assertNotIn(b"override-destination: true", sniffed)

    def test_P10_only_explicit_override_keeps_exact_main_control_rules_and_ports(self):
        manifest = self.manifest()
        body = A.expected_scoped_download_yaml(manifest)
        self.assertEqual(body.count(b"override-destination: true"), 2)
        self.assertNotIn(b"override-destination: false", body)
        self.assertIn(b"ports: ['34720', '34722', '34723']", body)
        self.assertTrue(body.endswith(
            b"rules:\n  - DOMAIN,download.business.0123456789abcdef.targetlab.test,Review\n"
            b"  - DOMAIN,download-proxy-only.business.0123456789abcdef.targetlab.test,controlled-proxy\n"
            b"  - MATCH,REJECT\n"))
        self.assertIn(b"proxies: [controlled-proxy, DIRECT]", body)
        self.assertNotIn(b"skip-cert-verify", body)
        self.assertNotIn(b"type: fallback", body)
        self.assertNotIn(b"QUIC", body)

    def test_override_requires_explicit_boolean_and_live_TLS_fixture(self):
        manifest = self.manifest()
        for bad in (1, "true", None):
            with self.subTest(value=bad), self.assertRaises(V.Rejected):
                A.expected_yaml(manifest, tls_identity_evidence=True, tls_override_destination=bad)
        with self.assertRaises(V.Rejected):
            A.expected_yaml(manifest, tls_override_destination=True)

    def test_P10_rejects_extra_or_foreign_download_scope(self):
        manifest = self.manifest()
        bad = copy.deepcopy(manifest)
        bad["download_targets"].append(copy.deepcopy(bad["download_targets"][0]))
        with self.assertRaises(V.Rejected):
            A.expected_scoped_download_yaml(bad)
        for url in ("https://foreign.example:34720", "http://download.business.0123456789abcdef.targetlab.test:34720",
                    "https://download.business.0123456789abcdef.targetlab.test:34720/extra",
                    "https://secret@download.business.0123456789abcdef.targetlab.test:34720"):
            bad = copy.deepcopy(manifest); bad["download_targets"][0]["url"] = url
            with self.subTest(url=url), self.assertRaises(V.Rejected):
                A.expected_scoped_download_yaml(bad)

    def test_download_cases_preserve_native_member_order_and_exact_other_rule(self):
        members={"positive":"controlled-proxy, DIRECT","reverse":"DIRECT, controlled-proxy",
                 "origin_limited":"controlled-proxy, DIRECT","group_no_direct":"controlled-proxy",
                 "ungranted_direct":"controlled-proxy, DIRECT"}
        for mode,ordered in members.items():
            with self.subTest(mode=mode):
                manifest=self.manifest();manifest["download_scenario"]=A.scoped_download_case(mode)["scene"]
                body=A.expected_scoped_download_yaml(manifest,mode)
                self.assertIn(("    proxies: ["+ordered+"]\n").encode(),body)
                self.assertEqual(3,len(body.split(b"rules:\n")[1].strip().splitlines()))
                self.assertIn(b"DOMAIN,download-proxy-only.business.0123456789abcdef.targetlab.test,controlled-proxy\n",body)
                self.assertTrue(body.endswith(b"  - MATCH,REJECT\n"))
                self.assertNotIn(b"type: fallback",body)
        self.assertEqual(A.expected_scoped_download_yaml(self.manifest()),A.expected_scoped_download_yaml(self.manifest(),"positive"))

    def test_download_case_oracle_rejects_unknown_modes_and_cross_scene(self):
        for mode in (None,True,"","arbitrary","reverse-extra"):
            with self.subTest(mode=mode),self.assertRaises(V.Rejected):A.expected_scoped_download_yaml(self.manifest(),mode)
        for mode in ("reverse","origin_limited"):
            manifest=self.manifest();manifest["download_scenario"]="proxy_slow_direct_fast_v1"
            with self.subTest(mode=mode),self.assertRaises(V.Rejected):A.expected_scoped_download_yaml(manifest,mode)

class P10EarlyProgressInputControls(unittest.TestCase):
    """Offline constructor guards, not Native/device/physical acceptance."""
    def manifest(self):
        manifest = P10OwnedDestinationOverrideControls().manifest()
        manifest["download_scenario"] = "early_progress_budget_v1"
        targets = []
        for scope, port in (("business", 34720), ("calibration", 34723)):
            for name in ("download", "download-proxy-only"):
                main = name == "download"
                item = {"name": name, "scope": scope,
                        "url": f"https://{name}.{scope}.{manifest['run_id']}.targetlab.test:{port if main else port+2}",
                        "scenario": "early_progress_budget_v1", "condition": "early_progress_budget" if main else "proxy_only",
                        "chunk_bytes": 16384, "stall_after_bytes": 0, "max_stall_ms": 0,
                        "direct_chunk_delay_us": 62500, "proxy_chunk_delay_us": 125000,
                        "body_bytes": 1081344 if main else 25,
                        "body_sha256": "a6e806e7b04f7d732128fb6ada106a98e149f92fada3c89c089b36942bc6c962" if main else
                                       "394d641c3757a831e8836a2c77df4639e5d0bedad67cf1bff4ed5cbc4795999d"}
                if main and scope == "business":
                    item.update(held_path_prefix="/v1/download-held/", held_body_bytes=32,
                                held_body_sha256="769fd15537f11bab308580b082d760babaef2a61ad19984e5f55f2847de71461",
                                held_max_wait_ms=90000)
                targets.append(item)
        manifest["download_targets"] = targets
        return manifest

    def test_explicit_case_freezes_sole_candidate_and_ordinary_post_pause_boundary(self):
        case = A.scoped_download_case("early_progress")
        self.assertEqual(case["scene"], "early_progress_budget_v1")
        self.assertEqual(A.P10_DOWNLOAD_SCENES[case["scene"]], ("early_progress_budget", 62500, 125000))
        self.assertEqual(case["members"], ["controlled-proxy", "DIRECT"])
        self.assertEqual((case["original"], case["candidate"], case["post_budget"]), ("controlled-proxy", "DIRECT", "controlled-proxy"))
        self.assertEqual((case["within_group"], case["direct_to_proxy"], case["proxy_to_direct"]), (True, False, True))
        self.assertEqual((case["expected_trials"], case["issued_trial_max_new_connections"], case["expected_resource_count"]), (1, 3, 8))
        self.assertEqual((case["expected_CONNECT_min"], case["expected_CONNECT_max"]), (6, 7))
        self.assertNotIn("expected_CONNECT", case)  # Exact count needs the actual ordinary Rank/source socket join.
        self.assertNotIn("warm", case)  # No successful three-trial comparison is claimed.
        self.assertEqual(case["post_pause_members"], ["controlled-proxy", "DIRECT"])
        case["members"].clear(); case["post_pause_members"].clear()
        self.assertEqual(A.scoped_download_case("early_progress")["post_pause_members"], ["controlled-proxy", "DIRECT"])
        self.assertEqual(A.scoped_download_case()["scene"], "proxy_slow_direct_fast_v1")

    def test_new_manifest_requires_explicit_case_and_keeps_yaml_permissions_and_rules(self):
        manifest = self.manifest()
        body = A.expected_scoped_download_yaml(manifest, "early_progress")
        old = copy.deepcopy(manifest); old["download_scenario"] = "proxy_slow_direct_fast_v1"
        self.assertEqual(body, A.expected_scoped_download_yaml(old, "positive"))
        self.assertIn(b"    proxies: [controlled-proxy, DIRECT]\n", body)
        self.assertIn(b"  store-selected: false\n", body)
        self.assertEqual(body.count(b"override-destination: true"), 2)
        self.assertEqual(len(body.split(b"rules:\n")[1].strip().splitlines()), 3)
        self.assertTrue(body.endswith(b"  - MATCH,REJECT\n"))
        self.assertNotIn(b"skip-cert-verify", body)
        for mode in ("positive", "reverse", "origin_limited", "group_no_direct", "ungranted_direct"):
            with self.subTest(mode=mode), self.assertRaises(V.Rejected):
                A.expected_scoped_download_yaml(manifest, mode)
        with self.assertRaises(V.Rejected): A.expected_scoped_download_yaml(manifest)
        for mode in ("early_progress_budget_v1", "early_progress_extra", True, None):
            with self.subTest(mode=mode), self.assertRaises(V.Rejected): A.scoped_download_case(mode)

    def test_new_case_rejects_cross_scene_incomplete_duplicate_and_wrong_run_manifest(self):
        for scene in (None, "proxy_slow_direct_fast_v1", "direct_slow_proxy_fast_v1", "origin_limited_v1", "early_progress_budget_v1_extra"):
            manifest = self.manifest(); manifest["download_scenario"] = scene
            with self.subTest(scene=scene), self.assertRaises(V.Rejected): A.expected_scoped_download_yaml(manifest, "early_progress")
        mutations = [lambda m: m.pop("download_scenario"), lambda m: m.update(run_id="foreign"),
                     lambda m: m["download_targets"].pop(),
                     lambda m: m["download_targets"].append(copy.deepcopy(m["download_targets"][0])),
                     lambda m: m["download_targets"].__setitem__(3, copy.deepcopy(m["download_targets"][2]))]
        for index, mutate in enumerate(mutations):
            manifest = self.manifest(); mutate(manifest)
            with self.subTest(mutation=index), self.assertRaises(V.Rejected): A.expected_scoped_download_yaml(manifest, "early_progress")

    def test_all_four_resources_require_exact_source_pacing_body_and_authority(self):
        for index in range(4):
            for key, value in (("scenario", "proxy_slow_direct_fast_v1"), ("condition", "both"),
                               ("chunk_bytes", 1), ("stall_after_bytes", 1), ("max_stall_ms", False),
                               ("direct_chunk_delay_us", 1), ("proxy_chunk_delay_us", 1),
                               ("body_bytes", 1), ("body_sha256", "0"*64),
                               ("url", "https://foreign.example:34720")):
                manifest = self.manifest(); manifest["download_targets"][index][key] = value
                with self.subTest(resource=index, key=key), self.assertRaises(V.Rejected):
                    A.expected_scoped_download_yaml(manifest, "early_progress")
        for url in ("http://download.calibration.0123456789abcdef.targetlab.test:34723",
                    "https://download.calibration.0123456789abcdef.targetlab.test:34723/extra",
                    "https://secret@download.calibration.0123456789abcdef.targetlab.test:34723",
                    "https://download.calibration.0123456789abcdef.targetlab.test:70000"):
            manifest = self.manifest(); manifest["download_targets"][2]["url"] = url
            with self.subTest(url=url), self.assertRaises(V.Rejected): A.expected_scoped_download_yaml(manifest, "early_progress")

    def test_only_original_business_main_keeps_exact_held_body_and_ninety_second_ceiling(self):
        for key, value in (("held_path_prefix", "/new/"), ("held_body_bytes", 31),
                           ("held_body_sha256", "0"*64), ("held_max_wait_ms", 90001)):
            manifest = self.manifest(); manifest["download_targets"][0][key] = value
            with self.subTest(key=key), self.assertRaises(V.Rejected): A.expected_scoped_download_yaml(manifest, "early_progress")
        for index in (1, 2, 3):
            manifest = self.manifest(); manifest["download_targets"][index]["held_max_wait_ms"] = 0
            with self.subTest(resource=index), self.assertRaises(V.Rejected): A.expected_scoped_download_yaml(manifest, "early_progress")


if __name__ == "__main__":
    unittest.main()
