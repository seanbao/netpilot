"""Synthetic validation controls only, never native/measured acceptance proof."""
import base64
import copy
import importlib.util
import json
from pathlib import Path
import tempfile
import unittest

ROOT = Path(__file__).resolve().parents[2]
SPEC = importlib.util.spec_from_file_location("scoped_fair20_audit", ROOT / "scripts/targetlab/verify_scoped_authority_fair20_report.py")
V = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(V)


def encoded_varint(value):
    value &= (1 << 64) - 1
    result = bytearray()
    while value >= 128:
        result.append((value & 127) | 128)
        value >>= 7
    result.append(value)
    return bytes(result)


def encoded_field(number, kind, value):
    result = encoded_varint((number << 3) | kind)
    if kind == 0:
        return result + encoded_varint(value)
    if kind == 2:
        return result + encoded_varint(len(value)) + value
    return result + value


def encode_message(protocol, name, value):
    """Tiny test-only encoder; intentionally not an additional product API."""
    if not name.startswith("netpilot."):
        name = "netpilot.v1." + name
    result = b""
    for number, field in protocol.messages[name].items():
        key = field["name"]
        if key not in value:
            continue
        items = value[key] if field["label"] == 3 else [value[key]]
        for item in items:
            kind = field["type"]
            if kind == 11:
                raw = encode_message(protocol, field["target"], item)
                result += encoded_field(number, 2, raw)
            elif kind == 9:
                result += encoded_field(number, 2, item.encode())
            elif kind == 12:
                result += encoded_field(number, 2, item)
            else:
                result += encoded_field(number, 0, int(item))
    return result


class Fair20ValidationControls(unittest.TestCase):
    def test_source_manifest_uses_retained_Path_component_order(self):
        files = [{"path": "internal/tls/codec.go", "sha256": "a" * 64},
                 {"path": "internal/tls.go", "sha256": "b" * 64}]
        original = sorted(files, key=lambda row: Path(row["path"]))
        self.assertEqual(V.source_manifest_hash(original), V.sha(V.go_json(original, sort=True)))
        string_sorted = sorted(files, key=lambda row: row["path"])
        self.assertNotEqual(original, string_sorted)
        self.reject("source_manifest_actual_Path_component_order", lambda: V.source_manifest_hash(string_sorted))

    @classmethod
    def setUpClass(cls):
        cls.protocol = V.Protocol((ROOT / "contracts/netpilot/v1/schema.pb").read_bytes())

    def reject(self, label, fn):
        with self.assertRaisesRegex(V.Rejected, label):
            fn()

    def test_reviewed_recovery_schema_change_preserves_exact_original_P11(self):
        current = (ROOT / "scripts/targetlab/descriptor_snapshots/pre-receipt-8c15.schema.pb").read_bytes()
        prior = (ROOT / "scripts/targetlab/descriptor_snapshots/p11-3080.schema.pb").read_bytes()
        historical = V.HistoricalP11Protocol(prior)
        recovery = V.HistoricalPreReceiptProtocol(current)
        self.assertEqual(V.sha(current), "8c15be426843b79faec1f4105e4a3d9050e348b8c933d74d07224a6627e971c7")
        self.assertEqual(V.sha(prior), "3080db6d04f2b02132fd754bc1a506aa93b61a546a44ab61813b2662f0e9af48")
        expected = {
            ("netpilot.v1.RuntimeNetworkContextSnapshot", 9): "stable_underlay_sha256",
            ("netpilot.v1.EnhancementGrantRuleBinding", 10): "rule_provider_semantic_sha256",
        }
        removed = set()

        def message(body, prefix):
            name = prefix + V.descriptor_text(V.numbered(body), 1)
            result = b""
            for number, kind, value in V.wire(body):
                if number == 2:
                    fields = V.numbered(value)
                    identity = (name, fields[3][0])
                    if identity in expected:
                        self.assertNotIn(identity, removed)
                        self.assertEqual(V.descriptor_text(fields, 1), expected[identity])
                        self.assertEqual(fields[4], [1])  # LABEL_OPTIONAL, implicit proto3 presence.
                        self.assertEqual(fields[5], [9])  # TYPE_STRING.
                        self.assertNotIn(9, fields)  # No oneof.
                        self.assertNotIn(17, fields)  # No explicit proto3 optional presence.
                        removed.add(identity)
                        continue
                if number == 3:
                    value = message(value, name + ".")
                result += encoded_field(number, kind, value)
            return result

        def file(body):
            prefix = V.descriptor_text(V.numbered(body), 2) + "."
            return b"".join(encoded_field(n, k, message(v, prefix) if n == 4 else v)
                            for n, k, v in V.wire(body))

        stripped = b"".join(encoded_field(n, k, file(v) if n == 1 else v) for n, k, v in V.wire(current))
        self.assertEqual(removed, set(expected))
        # Compare all retained bytes, not just field names or a refreshed hash.
        self.assertEqual(stripped, prior)
        self.assertEqual(recovery.enums, historical.enums)
        self.assertEqual(set(recovery.messages), set(historical.messages))

    def test_receipt_addition_preserves_exact_pre_receipt_schema(self):
        current = (ROOT / "scripts/targetlab/descriptor_snapshots/pre-draft-metadata-acec.schema.pb").read_bytes()
        receipt = V.HistoricalPreDraftMetadataProtocol(current)
        prior = (ROOT / "scripts/targetlab/descriptor_snapshots/pre-receipt-8c15.schema.pb").read_bytes()
        historical = V.HistoricalPreReceiptProtocol(prior)
        self.assertEqual(V.sha(current), "acec89af195f7f17931dee75da2645327cf5c8bbfa3f9583695f4e47b3ae5479")
        self.assertEqual(V.sha(prior), "8c15be426843b79faec1f4105e4a3d9050e348b8c933d74d07224a6627e971c7")
        expected = {
            ("netpilot.v1.ReportRuntimeObservationsRequest", 7): ("receipt_only", 8),
            ("netpilot.v1.ReportRuntimeObservationsResponse", 7): ("receipt", 11),
        }
        removed = set()
        removed_message = []
        removed_oneof = []

        def message(body, prefix):
            name = prefix + V.descriptor_text(V.numbered(body), 1)
            if name == "netpilot.v1.RuntimeObservationReportReceipt":
                removed_message.append(name)
                fields = V.numbered(body)[2]
                self.assertEqual([(V.descriptor_text(V.numbered(f), 1), V.numbered(f)[3][0], V.numbered(f)[5][0]) for f in fields],
                                 [("profile_id", 1, 9), ("committed_state_version", 2, 11)])
                return None
            result = b""
            for number, kind, value in V.wire(body):
                if number == 2:
                    fields = V.numbered(value)
                    identity = (name, fields[3][0])
                    if identity in expected:
                        self.assertNotIn(identity, removed)
                        field_name, field_type = expected[identity]
                        self.assertEqual(V.descriptor_text(fields, 1), field_name)
                        self.assertEqual(fields[4], [1])
                        self.assertEqual(fields[5], [field_type])
                        if field_name == "receipt_only":
                            self.assertEqual(fields[9], [0])
                            self.assertEqual(fields[17], [1])
                        else:
                            self.assertEqual(V.descriptor_text(fields, 6), ".netpilot.v1.RuntimeObservationReportReceipt")
                            self.assertNotIn(9, fields)
                            self.assertNotIn(17, fields)
                        removed.add(identity)
                        continue
                if number == 8 and name == "netpilot.v1.ReportRuntimeObservationsRequest":
                    self.assertEqual(V.descriptor_text(V.numbered(value), 1), "_receipt_only")
                    removed_oneof.append(name)
                    continue
                if number == 3:
                    value = message(value, name + ".")
                    if value is None:
                        continue
                result += encoded_field(number, kind, value)
            return result

        def file(body):
            prefix = V.descriptor_text(V.numbered(body), 2) + "."
            result = b""
            for number, kind, value in V.wire(body):
                if number == 4:
                    value = message(value, prefix)
                    if value is None:
                        continue
                result += encoded_field(number, kind, value)
            return result

        stripped = b"".join(encoded_field(n, k, file(v) if n == 1 else v) for n, k, v in V.wire(current))
        self.assertEqual(removed, set(expected))
        self.assertEqual(removed_message, ["netpilot.v1.RuntimeObservationReportReceipt"])
        self.assertEqual(removed_oneof, ["netpilot.v1.ReportRuntimeObservationsRequest"])
        self.assertEqual(stripped, prior)
        self.assertEqual(receipt.enums, historical.enums)
        self.assertEqual(set(receipt.messages) - {"netpilot.v1.RuntimeObservationReportReceipt"}, set(historical.messages))
        self.reject("current_schema_descriptor_hash", lambda: V.Protocol(prior))
        self.reject("historical_pre_receipt_schema_descriptor_hash", lambda: V.HistoricalPreReceiptProtocol(current))

    def test_P11_and_current_readers_require_exact_descriptors_and_wire_headers(self):
        prior = (ROOT / "scripts/targetlab/descriptor_snapshots/p11-3080.schema.pb").read_bytes()
        current = (ROOT / "contracts/netpilot/v1/schema.pb").read_bytes()
        historical = V.HistoricalP11Protocol(prior)
        self.reject("current_schema_descriptor_hash", lambda: V.Protocol(prior))
        self.reject("historical_p11_schema_descriptor_hash", lambda: V.HistoricalP11Protocol(current))
        self.reject("historical_p11_schema_descriptor_hash", lambda: V.HistoricalP11Protocol(prior + b"\x00"))
        for producer, consumer in ((self.protocol, historical), (historical, self.protocol)):
            request = dict(protocol_version=1, schema_fingerprint=producer.fingerprint, request_id="exact-schema:unit",
                           deadline_unix_ms=100, execute={"read_enhancement_grant_choices": {"profile_id": "owned"}})
            response = dict(protocol_version=1, schema_fingerprint=producer.fingerprint, request_id=request["request_id"],
                            completed_unix_ms=99, execute={"read_enhancement_grant_choices": {"profile_id": "owned"}})
            record = dict(label="actual157", request=base64.b64encode(encode_message(producer, "RequestEnvelope", request)).decode(),
                          response=base64.b64encode(encode_message(producer, "ResponseEnvelope", response)).decode())
            V.validate_wire([record], producer, 0, 100000000)
            self.reject("wire_protocol_schema", lambda: V.validate_wire([record], consumer, 0, 100000000))
            response["schema_fingerprint"] = consumer.fingerprint
            record["response"] = base64.b64encode(encode_message(producer, "ResponseEnvelope", response)).decode()
            self.reject("wire_protocol_schema", lambda: V.validate_wire([record], producer, 0, 100000000))

    def test_new_recovery_proofs_decode_without_backfilling_historical_messages(self):
        prior = V.HistoricalP11Protocol((ROOT / "scripts/targetlab/descriptor_snapshots/p11-3080.schema.pb").read_bytes())
        for message, base, key in (("RuntimeNetworkContextSnapshot", {"revision": 3}, "stable_underlay_sha256"),
                                   ("EnhancementGrantRuleBinding", {"kind": "Match"}, "rule_provider_semantic_sha256")):
            old_body = encode_message(prior, message, base)
            self.assertEqual(self.protocol.decode(message, old_body), prior.decode(message, old_body))
            self.assertNotIn(key, self.protocol.decode(message, old_body))
            value = {**base, key: "sha256:" + "a" * 64}
            current_body = encode_message(self.protocol, message, value)
            self.assertEqual(self.protocol.decode(message, current_body), value)
            self.reject("protobuf_unknown_current_field", lambda: prior.decode(message, current_body))
            self.reject("protobuf_duplicate_singular", lambda: self.protocol.decode(message, current_body + current_body))

    def test_original_P11_scoped_facts_do_not_become_current_acceptance(self):
        historical = V.HistoricalP11Protocol((ROOT / "scripts/targetlab/descriptor_snapshots/p11-3080.schema.pb").read_bytes())
        fixture = type(self)("test_current_scope_cache_and_normal_adoption_positive_control")
        fixture.protocol = historical
        arm, pair = fixture.scoped_fixture()
        V.validate_scoped(arm, pair, historical)
        self.reject("wire_protocol_schema", lambda: V.validate_scoped(arm, pair, self.protocol))

    def body_fixture(self, proxy=False):
        pair_id, request_id = "a" * 16, "req-" + "b" * 32
        name, target = ("beta", "B") if proxy else ("alpha", "A")
        payload = f"netpilot-targetlab-v1:{pair_id}:{name}:{request_id}\n" * 64
        response = dict(run_id=pair_id, request_id=request_id, target=name, scope="business",
                        egress="CONTROLLED_PROXY" if proxy else "DIRECT")
        if proxy:
            response["connection_id"] = "c" * 32
        response.update(observed_peer="127.0.0.1:32001" if proxy else "198.51.100.20:32001",
                        observed_local="127.0.0.1:8444" if proxy else "198.51.100.20:8443",
                        payload=payload, payload_sha256=V.sha(payload))
        body = V.go_json(response)
        receipt = dict(response=response, body_sha256=V.sha(body), body_bytes=len(body), method="GET", time="2026-10-04T00:00:00Z")
        pair = {"stable_fixture_plan": {"pair_id": pair_id, "LeafSHA256": "d" * 64}}
        identity = V.target_identity(pair_id, target)
        row = dict(cell={"target": target, "request_id": request_id}, complete=True, failure="",
                   body_bytes_base64=base64.b64encode(body).decode(), body_bytes=len(body), body_sha256=V.sha(body),
                   http_status=200, http_content_length=len(body), http_transfer_encoding=None,
                   response_eof=True, tls_verified=True, tls_leaf_sha256="d" * 64,
                   verified_server_response=response, source_receipt=receipt, actual_target_identity=identity,
                   actual_target_url=f"https://{identity['value']}:{identity['port']}", source_confirmed_egress=response["egress"])
        proxies = []
        if proxy:
            proxy_receipt = dict(connection_id="c" * 32, authority=f"{identity['value']}:8445", scope="business",
                                 outcome="connected", observed_client="198.51.100.20:31001",
                                 outbound_local=response["observed_peer"], outbound_remote=response["observed_local"])
            row["proxy_receipt"] = proxy_receipt
            proxies.append(proxy_receipt)
        return row, pair, [receipt], proxies

    def scoped_fixture(self):
        """Two synthetic A requests with exact mock wire joins, NOT a full run."""
        p = self.protocol
        h = lambda char: "sha256:" + char * 64
        pair_id = "a" * 16
        ns = 1800000000000000000
        ms = ns // 1000000
        state = {"lineage": "s1:" + "b" * 32, "generation": 7}
        choice = {"binding_ordinal": 0, "rule_space": "main", "rule_fingerprint": h("f"), "kind": "Match",
                  "descriptor_known": True, "original_adapter": "Review", "adapter_kind": "Selector", "adapter_is_group": True}
        permissions = dict(within_original_group=True, proxy_to_direct=True, direct_to_proxy=False, active_probe=False, hedge=False)
        original_group = dict(name="Review", semantic_sha256=h("8"), member_set_sha256=h("9"))
        rule = dict(rule_space="main", binding_ordinal=0, rule_fingerprint=h("f"), kind="Match", value="",
                    original_adapter_type="group", original_adapter="Review", original_adapter_sha256=h("8"), original_group=original_group)
        owner = "rm1:" + V.sha(pair_id + "/scoped_netpilot")[:32] + ":1"
        pub = dict(OwnerEpoch=owner, ArtifactSHA256=h("d"), NativeEpoch=15, RuleRevision=h("1"), ProxyRevision=h("2"))
        capture = dict(ProfileID="profile-synthetic", ProfileContentSHA256=h("c"), CollectionRevision=h("3"),
                       ConfigurationRevision=h("4"), CatalogIdentitySHA256=h("5"), Publication=pub,
                       CatalogCaptureID="catalog-synthetic", CaptureID="capture-synthetic", IssuedAtUnixMS=ms,
                       ValidUntilUnixMS=ms + 30000, SourceStateVersion=state)
        review = dict(profile_id=capture["ProfileID"], review_id="review-synthetic", review_sha256=h("6"),
                      configuration_revision=h("4"), collection_revision=h("a"), slot_revision=h("b"),
                      scope_sha256=h("7"), valid_until_unix_ms=ms + 30000, scope={"rule": rule}, permissions=permissions)
        record = dict(profile_id=capture["ProfileID"], record_id="record-synthetic", revision=3, record_sha256=h("e"),
                      slot_revision=h("0"), collection_epoch=3, desired_state="active")
        binding = copy.deepcopy(capture)
        del binding["SourceStateVersion"]
        binding.update(RecordID=record["record_id"], RecordRevision=3, RecordSHA256=h("e"), ScopeSHA256=h("7"),
                       SlotRevision=h("0"), Scope={"kind": "rule", "rule": rule}, Permissions={**permissions, "other_groups": []},
                       Roots=[dict(Name="DIRECT", Kind="Direct", RuntimeIdentity="rn1:direct"),
                              dict(Name="Review", Kind="Selector", RuntimeIdentity="rn1:review")])
        arm = dict(PairID=pair_id, Arm="scoped_netpilot", OriginalYAMLSHA="c" * 64, EngineYAMLSHA="d" * 64,
                   StartedUnixNS=ns, FinishedUnixNS=ns + 1000000000, Captures=[capture], Rows=[], Wire=[], ProxyReceipts=[])
        choices = dict(profile_id=capture["ProfileID"], source_state_version=state, configuration_revision=h("4"),
                       catalog_identity_sha256=h("5"), kind=2, total_choices=1, next_offset=1, rules=[choice])
        counter = 0

        def add(label, op, request, response, at, mutate=False):
            nonlocal counter
            counter += 1
            q = dict(protocol_version=1, schema_fingerprint=p.fingerprint, request_id=f"synthetic-wire-{counter}",
                     deadline_unix_ms=at + 10000, execute={op: request})
            if mutate:
                ref = dict(logical_id=f"m1:{at}:{at+3600000}:{counter:032x}", operation=p.operation_number(op),
                           payload_fingerprint="sha256:" + V.sha(V.go_json(request, sort=True)), created_unix_ms=at, expires_unix_ms=at + 3600000)
                q["mutation_ref"] = ref
                response = {"mutation": {"ref": ref, "state": 3, "state_version": state, "terminal_unix_ms": at}, "result": response}
            a = dict(protocol_version=1, schema_fingerprint=p.fingerprint, request_id=q["request_id"], completed_unix_ms=at,
                     execute={op: response})
            raw = base64.b64encode(encode_message(p, "ResponseEnvelope", a)).decode()
            arm["Wire"].append(dict(label=label, request=base64.b64encode(encode_message(p, "RequestEnvelope", q)).decode(), response=raw))
            return raw

        add("actual157", "read_enhancement_grant_choices", dict(profile_id=capture["ProfileID"], expected_state_version=state,
            expected_configuration_revision=h("4"), expected_artifact_sha256=h("d"), expected_owner_epoch=owner, kind=2, limit=128), choices, ms)
        add("actual158", "preview_enhancement_grant", dict(profile_id=capture["ProfileID"], expected_state_version=state,
            expected_configuration_revision=h("4"), catalog_identity_sha256=h("5"), permissions=permissions, rule={"binding_ordinal": 0}), {"review": review}, ms + 1)
        add("actual159", "confirm_enhancement_grant", dict(profile_id=review["profile_id"], review_id=review["review_id"], review_sha256=review["review_sha256"],
            expected_collection_revision=review["collection_revision"], expected_slot_revision=review["slot_revision"]), record, ms + 2, True)
        history_adoptions = []
        source = dict(configuration_revision=h("4"), catalog_identity_sha256=h("5"), record_sha256=h("e"), scope_sha256=h("7"), rule_space="main",
                      binding_ordinal=0, rule_fingerprint=h("f"), original_adapter="Review", network_context_id=V.network_id(h("c")),
                      dns_context_id="dns-network-v1:7:3:dns:2", publication=V.publication(binding))
        for index, phase in enumerate(("cold", "warm")):
            start, finish = ns + (index * 100 + 10) * 1000000, ns + (index * 100 + 20) * 1000000
            identity = V.target_identity(pair_id, "A")
            direct = "rn1:review/rn1:direct"
            proxy = "rn1:review/rn1:proxy"
            facts = dict(RankBasis="original_rule_preferred" if phase == "cold" else "highest_weighted_score",
                         ActualAttemptLane="ordered_prebusiness_fallback" if phase == "cold" else "rank_selected",
                         SelectedCandidateIdentity=proxy if phase == "cold" else direct, ComparisonIdentitySHA256="", TrialIdentitySHA256="")
            closed = dict(attempt_id=f"native-scoped-tcp-v1:{index+2}", kind="transport_closed", candidate=direct,
                          chain=["DIRECT", "Review"], up=1800, down=8500, selection=facts, source_binding=binding,
                          target={"identity": identity, "source": "explicit", "confidence": "observed"}, rule_fingerprint=h("f"),
                          started_unix_ns=start, observed_unix_ns=finish - 1000000, accepted=1, ignored=0)
            returned = {**closed, "kind": "adapter_return", "up": 0, "down": 0, "started_unix_ns": 0, "observed_unix_ns": 0}
            outcomes = [returned, closed]
            if phase == "cold":
                error = {**returned, "attempt_id": "native-scoped-tcp-v1:1", "kind": "adapter_error", "candidate": proxy, "chain": None,
                         "selection": {**facts, "ActualAttemptLane": "rank_selected"}}
                outcomes.insert(0, error)
                history_adoptions.append(dict(attempt_id=error["attempt_id"], stage="adapter_error", candidate_identity=proxy,
                    observed_at_unix_ms=start // 1000000, selection=V.selection(error["selection"], True)))
            history_adoptions.append(dict(attempt_id=closed["attempt_id"], stage="transport_closed", candidate_identity=direct,
                observed_at_unix_ms=closed["observed_unix_ns"] // 1000000, selection=V.selection(facts, True),
                adapter_chain=closed["chain"], upload_bytes=1800, download_bytes=8500))
            meta = dict(host=identity["value"], destinationPort="8443", network="tcp", type="Inner", sourceIP="127.0.0.1", sourcePort="34001",
                        routeOriginalAdapter="Review", routeRuleSpace="main", routeRuleIndexKnown=True, routeTargetHostSource="explicit",
                        routeTargetHostConfidence="observed", routeRuleFingerprint=h("f"), routeAuthorityEpoch=15,
                        routeAuthorityRuleRevision=h("1"), routeAuthorityProxyRevision=h("2"))
            row = dict(cell=dict(target="A", phase=phase, ordinal=1), actual_target_identity=identity,
                       started_unix_ns=start, finished_unix_ns=finish, body_bytes=5600, native_metadata=meta,
                       source_port_kind="synthetic_inner_ingress_not_application_socket", actual_scoped_native_outcomes=outcomes,
                       failed_native_attempts=1 if phase == "cold" else 0, actual_target_url=f"https://{identity['value']}:8443")
            current = dict(source_current=True, permission_current=True, receipt_custody_current=False, observed_at_unix_ms=finish // 1000000 + 1)
            entry = dict(id="entry-synthetic", record_id=record["record_id"], target=identity, observed_at_unix_ms=start // 1000000,
                         valid_until_unix_ms=start // 1000000 + 300000, source=source,
                         paths=[dict(retained_event_count=1)], transfer=dict(current=current, adoptions=copy.deepcopy(history_adoptions)))
            page = dict(profile_id=record["profile_id"], source_state_version=state, cache_revision=h("1"), read_revision=h("2"),
                        snapshot_id=f"snapshot-synthetic-{index}", snapshot_unix_ms=finish // 1000000 + 1,
                        entries=[entry], total_entries=1, next_offset=1, complete=True, selected_target=identity)
            raw = add("actual162", "read_runtime_enhancement_target_cache", {"first": {"profile_id": record["profile_id"], "target": identity, "page_size": 2}}, page, finish // 1000000 + 1)
            row["typed162_response_envelopes"] = [raw]
            arm["Rows"].append(row)
        arm["ProxyReceipts"] = [dict(scope="business", authority=arm["Rows"][0]["actual_target_identity"]["value"] + ":8443", outcome="denied_before_connect", observed_client="198.51.100.20:31000")]
        add("cleanup_actual160_revoke", "revoke_enhancement_grant", dict(profile_id=record["profile_id"], record_id=record["record_id"],
            expected_record_revision=3, expected_record_sha256=h("e"), expected_collection_revision=h("3"), expected_slot_revision=h("0")),
            {**record, "revision": 4, "desired_state": "revoked"}, ms + 200, True)
        return arm, {"stable_fixture_plan": {"pair_id": pair_id}}

    def mutate_page(self, arm, function):
        raw = arm["Rows"][-1]["typed162_response_envelopes"][0]
        decoded = self.protocol.decode("ResponseEnvelope", V.b64(raw))
        function(decoded["execute"]["read_runtime_enhancement_target_cache"])
        replacement = base64.b64encode(encode_message(self.protocol, "ResponseEnvelope", decoded)).decode()
        arm["Rows"][-1]["typed162_response_envelopes"][0] = replacement
        next(w for w in arm["Wire"] if w["response"] == raw)["response"] = replacement

    def test_actual_body_and_proxy_socket_positive_controls(self):
        for proxy in (False, True):
            V.validate_body(*self.body_fixture(proxy))

    def test_current_scope_cache_and_normal_adoption_positive_control(self):
        arm, pair = self.scoped_fixture()
        V.validate_scoped(arm, pair, self.protocol)
        # Mock scope/current flags are parser controls, NOT native capabilities.

    def test_MATCH_review_cannot_borrow_a_RULE_SET_provider_proof(self):
        arm, pair = self.scoped_fixture()
        record = next(row for row in arm["Wire"] if row["label"] == "actual158")
        response = self.protocol.decode("ResponseEnvelope", V.b64(record["response"]))
        response["execute"]["preview_enhancement_grant"]["review"]["scope"]["rule"]["rule_provider_semantic_sha256"] = "sha256:" + "a" * 64
        record["response"] = base64.b64encode(encode_message(self.protocol, "ResponseEnvelope", response)).decode()
        self.reject("grant_MATCH_has_no_rule_provider", lambda: V.validate_scoped(arm, pair, self.protocol))

    def test_native_binding_cannot_add_an_unreviewed_provider_proof(self):
        arm, pair = self.scoped_fixture()
        arm["Rows"][0]["actual_scoped_native_outcomes"][0]["source_binding"]["Scope"]["rule"]["rule_provider_semantic_sha256"] = "sha256:" + "a" * 64
        self.reject("native_binding_exact_reviewed_scope", lambda: V.validate_scoped(arm, pair, self.protocol))

    def test_missing_origin_receipt(self):
        row, pair, _, proxies = self.body_fixture()
        self.reject("origin_receipt", lambda: V.validate_body(row, pair, [], proxies))

    def test_wrong_body_hash(self):
        row, pair, sources, proxies = self.body_fixture()
        row["body_sha256"] = "0" * 64
        self.reject("wrong_body_hash", lambda: V.validate_body(row, pair, sources, proxies))

    def test_false_complete_eof_TLS_and_content_length(self):
        for key, value in (("response_eof", False), ("tls_verified", False), ("http_content_length", 1), ("http_status", 302), ("http_transfer_encoding", ["chunked"])):
            row, pair, sources, proxies = self.body_fixture()
            row[key] = value
            self.reject("whole_", lambda: V.validate_body(row, pair, sources, proxies))

    def test_wrong_proxy_socket_join(self):
        row, pair, sources, proxies = self.body_fixture(True)
        proxies[0]["outbound_remote"] = "127.0.0.1:8443"
        self.reject("wrong_proxy_socket_join", lambda: V.validate_body(row, pair, sources, proxies))

    def test_duplicate_origin_receipt(self):
        row, pair, sources, proxies = self.body_fixture()
        sources += sources
        self.reject("origin_receipt", lambda: V.validate_body(row, pair, sources, proxies))

    def test_missing_client_calibration_fields_rejected(self):
        row, pair, _, _ = self.body_fixture()
        del row["response_eof"]
        self.reject("full_client_evidence_missing", lambda: V.full_client(row, pair["stable_fixture_plan"]))

    def test_exact_permission_presence_controls(self):
        permissions = dict(within_original_group=True, proxy_to_direct=True, direct_to_proxy=False, active_probe=False, hedge=False, other_groups=[])
        V.validate_permissions(permissions)
        for key in list(permissions):
            changed = copy.deepcopy(permissions)
            if key == "other_groups":
                changed[key] = [{"name": "unauthorized"}]
            else:
                del changed[key]
            self.reject("explicit_permissions", lambda: V.validate_permissions(changed))

    def test_wrong_rule_scope(self):
        arm, pair = self.scoped_fixture()
        arm["Rows"][0]["actual_scoped_native_outcomes"][0]["source_binding"]["Scope"]["rule"]["original_adapter"] = "Other"
        self.reject("native_binding_exact_reviewed_scope", lambda: V.validate_scoped(arm, pair, self.protocol))

    def test_wrong_owner_or_artifact(self):
        for key in ("OwnerEpoch", "ArtifactSHA256"):
            arm, pair = self.scoped_fixture()
            arm["Rows"][0]["actual_scoped_native_outcomes"][0]["source_binding"]["Publication"][key] = "wrong"
            self.reject("wrong_owner_or_artifact", lambda: V.validate_scoped(arm, pair, self.protocol))

    def test_stale_source_lease(self):
        arm, pair = self.scoped_fixture()
        arm["Rows"][0]["actual_scoped_native_outcomes"][0]["source_binding"]["ValidUntilUnixMS"] -= 30000
        self.reject("stale_grant_source_lease", lambda: V.validate_scoped(arm, pair, self.protocol))

    def test_wrong_network_and_DNS(self):
        for key in ("network_context_id", "dns_context_id"):
            arm, pair = self.scoped_fixture()
            self.mutate_page(arm, lambda page: page["entries"][0]["source"].update({key: "wrong"}))
            self.reject("typed162_full_source_network_DNS_join", lambda: V.validate_scoped(arm, pair, self.protocol))

    def test_no_normal_current_permission(self):
        arm, pair = self.scoped_fixture()
        self.mutate_page(arm, lambda page: page["entries"][0]["transfer"]["current"].update(permission_current=False))
        self.reject("normal_adoption_live_source_permission", lambda: V.validate_scoped(arm, pair, self.protocol))

    def test_fabricated_adoption_candidate(self):
        arm, pair = self.scoped_fixture()
        self.mutate_page(arm, lambda page: page["entries"][0]["transfer"]["adoptions"][-1].update(candidate_identity="different"))
        self.reject("normal_adoption_exact_actual_native_join", lambda: V.validate_scoped(arm, pair, self.protocol))

    def test_real_other_target_adoption_cannot_be_mixed_into_warm_A(self):
        arm, pair = self.scoped_fixture()
        history = {(r["attempt_id"], r["kind"]): r for row in arm["Rows"] for r in row["actual_scoped_native_outcomes"]
                   if r["kind"] in ("adapter_error", "transport_closed")}
        other = copy.deepcopy(arm["Rows"][0]["actual_scoped_native_outcomes"][-1])
        other.update(attempt_id="native-scoped-tcp-v1:independent-B", candidate="rn1:review/rn1:proxy", chain=["controlled-proxy", "Review"])
        other["target"]["identity"] = V.target_identity(arm["PairID"], "B")
        history[other["attempt_id"], other["kind"]] = other
        adoption = dict(attempt_id=other["attempt_id"], stage="transport_closed", candidate_identity=other["candidate"],
                        adapter_chain=other["chain"], upload_bytes=other["up"], download_bytes=other["down"],
                        observed_at_unix_ms=other["observed_unix_ns"] // 1000000, selection=V.selection(other["selection"], True))
        self.mutate_page(arm, lambda page: page["entries"][0]["transfer"]["adoptions"].append(adoption))
        wire = V.validate_wire(arm["Wire"], self.protocol, arm["StartedUnixNS"], arm["FinishedUnixNS"])
        grant = V.validate_grant(arm, wire)
        # Independent history contains a genuinely different target-shaped
        # fact. Candidate/stage/bytes joins alone must never admit it into A.
        self.reject("normal_adoption_exact_historical_target", lambda: V.validate_cache_pages(arm["Rows"][-1], arm, grant, self.protocol, history))

    def test_duplicate_wire_request_id(self):
        arm, pair = self.scoped_fixture()
        q = self.protocol.decode("RequestEnvelope", V.b64(arm["Wire"][1]["request"]))
        a = self.protocol.decode("ResponseEnvelope", V.b64(arm["Wire"][1]["response"]))
        request_id = self.protocol.decode("RequestEnvelope", V.b64(arm["Wire"][0]["request"]))["request_id"]
        q["request_id"] = a["request_id"] = request_id
        arm["Wire"][1]["request"] = base64.b64encode(encode_message(self.protocol, "RequestEnvelope", q)).decode()
        arm["Wire"][1]["response"] = base64.b64encode(encode_message(self.protocol, "ResponseEnvelope", a)).decode()
        self.reject("wire_unique_request_correlation", lambda: V.validate_scoped(arm, pair, self.protocol))

    def test_extra_or_duplicate_cache_page(self):
        arm, pair = self.scoped_fixture()
        arm["Rows"][-1]["typed162_response_envelopes"] *= 2
        self.reject("typed162_nonterminal_page", lambda: V.validate_scoped(arm, pair, self.protocol))

    def test_native_health_cannot_seed_warm(self):
        arm, pair = self.scoped_fixture()
        arm["Rows"][-1]["actual_scoped_native_outcomes"][-1]["target"] = copy.deepcopy(arm["Rows"][-1]["actual_scoped_native_outcomes"][-1]["target"])
        arm["Rows"][-1]["actual_scoped_native_outcomes"][-1]["target"]["identity"]["value"] = "health.business.other.targetlab.test"
        self.reject("actual_native_target_rule_source", lambda: V.validate_scoped(arm, pair, self.protocol))

    def test_cold_proxy_denial_cannot_have_upstream_socket(self):
        arm, pair = self.scoped_fixture()
        arm["ProxyReceipts"][0]["outbound_local"] = "198.51.100.20:32001"
        self.reject("prebusiness_CONNECT_denial_actual_zero_upstream", lambda: V.validate_scoped(arm, pair, self.protocol))

    def test_proxy_receipt_client_must_be_actual_owned_address(self):
        row, pair, sources, proxies = self.body_fixture(True)
        proxies[0]["observed_client"] = "203.0.113.1:31001"
        self.reject("proxy_actual_owned_client_socket", lambda: V.validate_body(row, pair, sources, proxies))

    def test_default_nonoptional_scalar_canonicalization(self):
        p = self.protocol
        self.assertEqual(p.canonical_mutation("RevokeEnhancementGrantRequest", {"expected_collection_revision": "", "expected_record_revision": 0}), {})
        self.assertEqual(p.canonical_mutation("EnhancementGrantPermissionIntent", {"within_original_group": False}), {"within_original_group": False})
        arm, _ = self.scoped_fixture()
        w = arm["Wire"][-1]
        q = p.decode("RequestEnvelope", V.b64(w["request"]))
        a = p.decode("ResponseEnvelope", V.b64(w["response"]))
        op = "revoke_enhancement_grant"
        q["execute"][op]["expected_collection_revision"] = ""
        ref = q["mutation_ref"]
        # Intentionally use the WRONG all-decoded-fields oracle. Go omits the
        # empty scalar, so even a matching fake receipt must not validate.
        ref["payload_fingerprint"] = "sha256:" + V.sha(V.go_json(q["execute"][op], sort=True))
        a["execute"][op]["mutation"]["ref"] = ref
        self.reject("mutation_canonical_payload_fingerprint", lambda: V.mutation(q, a["execute"][op], op, p))

    def test_cleanup_zero_known_not_accepted_flag(self):
        arm = {"Cleanup": dict(accepted=True, elapsed_ms=1, errors=[], physical_TUN=False, exact_scoped_revoke_clear=True,
                               owned_connection_count_known=True, lab_resources=dict(close_requested=True, close_completed=True, active_connections=1))}
        self.reject("cleanup_actual_known_zero", lambda: V.validate_cleanup(arm))
        arm["Cleanup"]["lab_resources"]["active_connections"] = False
        self.reject("cleanup_actual_known_zero", lambda: V.validate_cleanup(arm))

    def test_full_grid_counts_failures_and_rejects_dropped_row(self):
        rows = [dict(cell=cell, complete=False, failure="retained_synthetic_failure") for _, _, _, cells in V.schedule("a" * 16)
                for arm in V.ARMS for cell in cells[arm]]
        V.grid(rows)
        self.assertEqual(len(rows), 480)
        self.reject("full_480_rows_required", lambda: V.grid(rows[:-1]))
        duplicate = copy.deepcopy(rows)
        duplicate[-1]["cell"]["request_id"] = duplicate[0]["cell"]["request_id"]
        self.reject("duplicate_request_id", lambda: V.grid(duplicate))

    def test_seeded_schedule_and_even_target_order(self):
        schedule = V.schedule("a" * 16)
        self.assertEqual(len(schedule), 60)
        self.assertEqual({tuple(item[2]) for item in schedule}, {tuple(item[2]) for item in V.schedule("a" * 16)})
        even = next(cells for scenario, block, _, cells in schedule if scenario == "E3" and block == 2)
        self.assertEqual([c["target"] for c in even[V.ARMS[0]]], ["B", "A", "B", "A"])

    def test_no_full_positive_for_missing_reports_or_passed_flag(self):
        with tempfile.TemporaryDirectory() as tmp:
            result = V.verify(Path(tmp))
            self.assertFalse(result["accepted_full_batch"])
            self.assertFalse(result["physical_nonlocal"])
            self.assertFalse(result["whole_goal"])

    def test_json_nan_duplicate_and_boolean_integer_rejected(self):
        self.reject("json_nonfinite", lambda: V.json_bytes(b'{"x":NaN}'))
        self.reject("json_duplicate", lambda: V.json_bytes(b'{"x":1,"x":2}'))
        self.reject("not_integer", lambda: V.integer(True, "not_integer"))

    def test_bounded_wire_duplicate_unknown_oneof_truncated(self):
        p = self.protocol
        raw = encoded_field(1, 0, 1) * 2
        self.reject("protobuf_duplicate_singular", lambda: p.decode("RequestEnvelope", raw))
        self.reject("protobuf_unknown_current_field", lambda: p.decode("RequestEnvelope", encoded_field(99999, 0, 1)))
        self.reject("protobuf_truncated_length", lambda: p.decode("RequestEnvelope", b'\x12\x04x'))
        fields = p.messages["netpilot.v1.RequestEnvelope"]
        arms = [(n, f) for n, f in fields.items() if f["oneof"] is not None and not f["optional"]]
        self.assertGreaterEqual(len(arms), 2)
        raw = encoded_field(arms[0][0], 2, b'') + encoded_field(arms[1][0], 2, b'')
        self.reject("protobuf_conflicting_oneof", lambda: p.decode("RequestEnvelope", raw))

    def test_signed_int32_ten_byte_and_unknown_enum(self):
        field = dict(type=5, target="")
        self.assertEqual(self.protocol.scalar(field, 0, (1 << 64) - 1, 0), -1)
        self.assertEqual(self.protocol.scalar(field, 0, (1 << 64) - (1 << 31), 0), -(1 << 31))
        self.assertEqual(self.protocol.scalar(field, 0, (1 << 31) - 1, 0), (1 << 31) - 1)
        enum_field = next(f for f in self.protocol.messages["netpilot.v1.MutationRef"].values() if f["type"] == 14)
        self.reject("protobuf_unknown_current_enum", lambda: self.protocol.scalar(enum_field, 0, 99999, 0))
        self.reject("protobuf_uint32_overflow", lambda: self.protocol.scalar(dict(type=13), 0, 1 << 32, 0))


if __name__ == "__main__":
    unittest.main()
