import base64
import json
import hashlib
from pathlib import Path
import tempfile
import unittest

from scripts.check_bridge_contract import (
    BridgeContractVerificationError,
    _validate_target_read_pair,
    _validate_scoped_cache_request,
    _validate_scoped_cache_pair,
    _validate_scoped_f8_source,
    _validate_scoped_packet_evidence,
    validate_scoped_udp_evidence_schema,
    _validate_scoped_f8_transfer,
    _validate_live_selector_response,
    _validate_target_verification_request,
    _validate_target_verification_pair,
    canonical_source_sha256,
    expected_protoc_version,
    update_fixture_fingerprint,
    validate_diagnostics_export_fixture_family,
    validate_fixture,
    validate_fixture_pair_semantics,
    validate_fixture_trace_correlation,
    validate_profile_content_fixture_family,
    validate_runtime_change_fixture_family,
    validate_runtime_metric_sample_fixture_family,
    validate_runtime_observation_fixture_family,
    validate_route_plan_schema_sync,
    verify_bridge_contract,
)


FINGERPRINT = "sha256:" + "a" * 64


class WaveV3ContractTest(unittest.TestCase):
    ROOT = Path(__file__).resolve().parents[2] / "contracts/netpilot/v1/testdata"

    def test_stopped_selector_read_cannot_return_live_owner_or_members(self):
        path = self.ROOT / "read_live_selector_groups/stopped.response.json"
        snapshot = json.loads(path.read_text())["execute"]["readLiveSelectorGroups"]
        _validate_live_selector_response(snapshot, path)
        for field, value in (("ownerEpoch", "rm1:" + "a" * 32 + ":1"),
                             ("proxyRevision", "17"), ("groups", [{}])):
            with self.subTest(field=field), self.assertRaisesRegex(
                BridgeContractVerificationError, "stopped response exposes runtime state"
            ):
                _validate_live_selector_response({**snapshot, field: value}, path)

    def test_scoped_tls_wire_tags_and_presence_are_pinned(self):
        source = self.ROOT.parent
        validate_scoped_udp_evidence_schema(source)
        for owner, old, new in (
            ("control.proto", "last_tls_hello_race = 14", "last_tls_hello_race = 15"),
            ("control.proto", "RuntimeEnhancementTLSHelloRace last_tls", "bytes last_tls"),
            ("read_models.proto", "string primary_candidate_identity = 1", "string primary_candidate_identity = 7"),
            ("read_models.proto", "uint64 client_hello_to_server_hello_us", "int64 client_hello_to_server_hello_us"),
        ):
            with self.subTest(old=old), tempfile.TemporaryDirectory() as directory:
                root = Path(directory)
                for name in ("control.proto", "read_models.proto"):
                    text = (source / name).read_text()
                    (root / name).write_text(text.replace(old, new) if name == owner else text)
                with self.assertRaises(BridgeContractVerificationError):
                    validate_scoped_udp_evidence_schema(root)

    def test_udp_transfer_and_tls_race_are_strictly_protocol_bound(self):
        import copy
        path = self.ROOT / "read_runtime_enhancement_target_cache/protocol-evidence.response.json"
        page = json.loads(path.read_text())["execute"]["readRuntimeEnhancementTargetCache"]
        now = int(page["snapshotUnixMs"])
        tcp, udp = page["entries"]
        for row in (tcp, udp):
            _validate_scoped_packet_evidence(row, now, path)
        for label, base, mutate in (
            ("udp race", udp, lambda r: r.update(lastTlsHelloRace=tcp["lastTlsHelloRace"])),
            ("foreign winner", tcp, lambda r: r["lastTlsHelloRace"].update(winnerCandidateIdentity="foreign")),
            ("one actor", tcp, lambda r: r["lastTlsHelloRace"].update(secondaryCandidateIdentity=r["lastTlsHelloRace"]["primaryCandidateIdentity"])),
            ("future race", tcp, lambda r: r["lastTlsHelloRace"].update(observedAtUnixMs=str(now+1))),
            ("udp trial", udp, lambda r: r["transfer"].update(trial={})),
            ("short window", udp, lambda r: r["transfer"]["paths"][0].update(minSampleDurationMs="2000")),
            ("TCP datagrams", udp, lambda r: r["target"].update(protocol="tcp")),
            ("one cohort", udp, lambda r: r["transfer"].update(state="comparison_ready")),
        ):
            with self.subTest(label=label):
                bad = copy.deepcopy(base)
                mutate(bad)
                with self.assertRaises(BridgeContractVerificationError):
                    _validate_scoped_packet_evidence(bad, now, path)

    def test_quic_verification_modes_require_udp_and_layer_specific_evidence(self):
        path = self.ROOT / "verify_runtime_target/begin.request.json"
        begin = json.loads(path.read_text())["execute"]["verifyRuntimeTarget"]["begin"]
        udp = {**begin["target"], "protocol": "udp"}
        quic = {**begin, "target": udp, "verificationMode": "quic_handshake"}
        _validate_target_verification_request({"begin": begin}, path)
        _validate_target_verification_request({"begin": quic}, path)
        for wrong in ({**begin, "target": udp}, {**begin, "verificationMode": "quic_handshake"},
                      {**quic, "verificationMode": "http3"}, {**quic, "verificationMode": ""}):
            with self.assertRaises(BridgeContractVerificationError):
                _validate_target_verification_request({"begin": wrong}, path)

        contract = {"path": "/verify", "statusCode": 200, "bodySha256": "c" * 64, "bodyLimit": 8}
        h3 = {"begin": {**quic, "verificationMode": "http3", "httpContract": contract}}
        _validate_target_verification_request(h3, path)
        proof = {
            "path": "DIRECT", "actualAdapter": "DIRECT", "target": udp,
            "contextValid": True,
            "certificateSha256": "a" * 64, "negotiatedAlpn": "h3", "quicHandshakeMs": 6,
            "layers": [{"name": "quic_handshake", "outcome": "verified"}, {"name": "http3", "outcome": "verified"}],
            "httpStatus": 200, "httpContractId": "d" * 64, "bodyComplete": True, "bodySha256": "c" * 64, "bodyBytes": 8,
        }
        response = {"ticket": begin["ticket"], "profileId": begin["profileId"], "target": udp,
                    "manualScope": "manual_target_no_app_identity", "disposition": "completed",
                    "verificationMode": "http3", "results": [proof]}
        _validate_target_verification_pair(h3, response, path)
        for bad in ({**proof, "negotiatedAlpn": "h2"}, {**proof, "bodyComplete": False},
                    {**proof, "layers": [{"name": "tls", "outcome": "verified"}]},
                    {**proof, "layers": [{"name": "http3", "outcome": "verified"}]}):
            with self.assertRaises(BridgeContractVerificationError):
                _validate_target_verification_pair(h3, {**response, "results": [bad]}, path)


class RoutePlanSchemaSyncTest(unittest.TestCase):
    CORE = "internal/routing/route_plan_snapshot.go"
    ANDROID = "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/AndroidHostInternalRuntimeCore.kt"
    MOCK = "ui/flutter/android/app/src/test/kotlin/app/netpilot/android/AndroidHostInternalRuntimeCoreTest.kt"

    def fixture(self, repository, core="5", android="5", mock="5"):
        sources = {
            self.CORE: f"const (\n    RoutePlanSnapshotSchemaVersion uint32 = {core}\n)\n",
            self.ANDROID: f"    require(response.schemaVersion == {android})\n",
            self.MOCK: (
                "    private fun snapshotResponse(request: RequestEnvelope): BuildRoutePlanSnapshotResponse {\n"
                "        val context = request.execute.buildRoutePlanSnapshot.context\n"
                "        return BuildRoutePlanSnapshotResponse.newBuilder()\n"
                '            .setCanonicalSnapshotJson(ByteString.copyFromUtf8("{}"))\n'
                f"            .setSchemaVersion({mock})\n"
                "            .build()\n"
                "    }\n"
            ),
        }
        for relative, source in sources.items():
            path = repository / relative
            path.parent.mkdir(parents=True, exist_ok=True)
            path.write_text(source, encoding="utf-8")
        return sources

    def test_current_schema_matches_and_unrelated_setter_is_not_the_mock(self):
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            sources = self.fixture(repository)
            validate_route_plan_schema_sync(repository)
            (repository / self.ANDROID).write_text(
                sources[self.ANDROID] + '    val note = "response.schemaVersion == 4 at https://example.test/"\n',
                encoding="utf-8",
            )
            (repository / self.MOCK).write_text(
                sources[self.MOCK] + "    fun unrelatedResponse() = OtherResponse.newBuilder().setSchemaVersion(4).build()\n",
                encoding="utf-8",
            )
            validate_route_plan_schema_sync(repository)

    def test_drift_is_rejected_even_when_android_and_mock_agree(self):
        for core, android, mock in (("5", "4", "4"), ("5", "5", "4"), ("6", "5", "5")):
            with self.subTest(core=core, android=android, mock=mock), tempfile.TemporaryDirectory() as directory:
                repository = Path(directory)
                self.fixture(repository, core, android, mock)
                with self.assertRaises(BridgeContractVerificationError):
                    validate_route_plan_schema_sync(repository)

    def test_missing_ambiguous_and_union_guards_fail_closed(self):
        changes = (
            (self.CORE, ""),
            (self.CORE, "    RoutePlanSnapshotSchemaVersion uint32 = 5\n" * 2),
            (self.CORE, "const note = `\n    RoutePlanSnapshotSchemaVersion uint32 = 5\n`\n"),
            (self.ANDROID, ""),
            (self.ANDROID, "    require(response.schemaVersion == 5)\n" * 2),
            (self.ANDROID, "    require(response.schemaVersion == 4 || response.schemaVersion == 5)\n"),
            (self.ANDROID, "    require(response.schemaVersion in setOf(4, 5))\n"),
            (self.ANDROID, "    require(response.schemaVersion == 5 || true)\n"),
            (self.ANDROID, "/*\n    require(response.schemaVersion == 5)\n*/\n"),
            (self.ANDROID, '    val note = """\n    require(response.schemaVersion == 5)\n    """\n'),
            (self.ANDROID, '    val note = "require(response.schemaVersion == 5)"\n'),
            (self.MOCK, ""),
        )
        for relative, replacement in changes:
            with self.subTest(relative=relative, replacement=replacement), tempfile.TemporaryDirectory() as directory:
                repository = Path(directory)
                self.fixture(repository)
                (repository / relative).write_text(replacement, encoding="utf-8")
                with self.assertRaises(BridgeContractVerificationError):
                    validate_route_plan_schema_sync(repository)
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            sources = self.fixture(repository)
            for replacement in (
                sources[self.MOCK] * 2,
                sources[self.MOCK].replace("            .setSchemaVersion(5)\n", ""),
                sources[self.MOCK].replace("            .setSchemaVersion(5)\n", "            .setSchemaVersion(5)\n" * 2),
                sources[self.MOCK].replace("    }\n", ""),
                sources[self.MOCK].replace("            .setSchemaVersion(5)\n", "").replace(
                    "        return BuildRoutePlanSnapshotResponse.newBuilder()",
                    '        val note = """\n            .setSchemaVersion(5)\n        """\n'
                    "        return BuildRoutePlanSnapshotResponse.newBuilder()",
                ),
                sources[self.MOCK].replace("            .setSchemaVersion(5)\n", "").replace(
                    "        return BuildRoutePlanSnapshotResponse.newBuilder()",
                    '        val note = ".setSchemaVersion(5)"\n'
                    "        return BuildRoutePlanSnapshotResponse.newBuilder()",
                ),
            ):
                with self.subTest(replacement=replacement):
                    (repository / self.MOCK).write_text(replacement, encoding="utf-8")
                    with self.assertRaises(BridgeContractVerificationError):
                        validate_route_plan_schema_sync(repository)

    def test_nonpositive_or_nonliteral_versions_fail_closed(self):
        for field in ("core", "android", "mock"):
            for value in ("0", "-1", "SCHEMA", "5 + 0", "0x5"):
                with self.subTest(field=field, value=value), tempfile.TemporaryDirectory() as directory:
                    repository = Path(directory)
                    self.fixture(repository, **{field: value})
                    with self.assertRaises(BridgeContractVerificationError):
                        validate_route_plan_schema_sync(repository)

    def test_update_cannot_regenerate_around_schema_drift(self):
        with tempfile.TemporaryDirectory() as directory:
            repository = Path(directory)
            self.fixture(repository, android="4", mock="4")
            for update in (False, True):
                with self.subTest(update=update), self.assertRaisesRegex(
                    BridgeContractVerificationError, "RoutePlanSnapshot schema sync",
                ):
                    verify_bridge_contract(repository, update=update)
            self.assertFalse((repository / "contracts/netpilot/v1/schema.pb").exists())


class BridgeContractCheckTest(unittest.TestCase):
    def test_scoped_f8_source_is_exact_metadata_not_a_serialized_capability(self):
        path = Path("scoped-f8-source.json")
        source = {"configurationRevision": "actual-config", "catalogIdentitySha256": FINGERPRINT,
                  "recordSha256": FINGERPRINT, "scopeSha256": FINGERPRINT, "ruleSpace": "actual-subrule",
                  "bindingOrdinal": 7, "ruleFingerprint": "actual-fingerprint", "originalAdapter": "Original",
                  "networkContextId": "network", "dnsContextId": "dns", "publication": {
                      "ownerEpoch": "owner", "artifactSha256": FINGERPRINT, "nativeEpoch": str(2**64 - 1),
                      "ruleRevision": "rules", "proxyRevision": "proxies"}}
        _validate_scoped_f8_source(source, path)
        for change in ({"lease": "caller"}, {"bindingOrdinal": -1}, {"scopeSha256": "forged"}, {"publication": {"nativeEpoch": "0"}}):
            with self.subTest(change=change), self.assertRaises(BridgeContractVerificationError):
                _validate_scoped_f8_source(source | change, path)

    def test_scoped_f8_optional_current_budget_and_actual_lane_are_not_success(self):
        path = Path("scoped-f8-projection.json")
        trial = {"identitySha256": FINGERPRINT, "decisionTrialIdentitySha256": "sha256:" + "b" * 64,
                 "baselineIdentity": "baseline", "candidateIdentity": "candidate", "issuedAtUnixMs": "100",
                 "validUntilUnixMs": "60100", "maxNewConnections": 3, "maxConcurrentConnections": 1, "dialTimeoutMs": 1000}
        adoption = {"attemptId": "actual-attempt", "stage": "adapter_return", "candidateIdentity": "baseline",
                    "observedAtUnixMs": "101", "selection": {"rankBasis": "target_transfer_preferred",
                    "actualAttemptLane": "ordered_prebusiness_fallback", "selectedCandidateIdentity": "candidate"}}
        value = {"state": "trial_issued", "createdAtUnixMs": "100", "validUntilUnixMs": "300100",
                 "historicalOnly": True, "trial": trial, "adoptions": [adoption],
                 "current": {"observedAtUnixMs": "102", "permissionCurrent": False}}
        _validate_scoped_f8_transfer(value, path)
        for basis in ("transfer_consistency_preferred", "transfer_baseline_retained"):
            with self.subTest(basis=basis):
                copy = json.loads(json.dumps(value))
                selection = copy["adoptions"][0]["selection"]
                selection.update(rankBasis=basis, comparisonIdentitySha256=FINGERPRINT)
                with self.assertRaises(BridgeContractVerificationError):
                    _validate_scoped_f8_transfer(copy, path)
                selection.update(actualAttemptLane="rank_selected", selectedCandidateIdentity="baseline")
                _validate_scoped_f8_transfer(copy, path)
        zero = json.loads(json.dumps(value))
        zero["current"]["trial"] = {"identitySha256": FINGERPRINT, "observedAtUnixMs": "102",
                                    "usedConnections": 3, "activeConnections": 0, "remainingConnections": 0, "retired": False}
        _validate_scoped_f8_transfer(zero, path)
        mutations = [
            lambda v: v.update(historicalOnly=False),
            lambda v: v.update(comparisonIdentitySha256=0),
            lambda v: v["adoptions"][0].update(stage="http_completed"),
            lambda v: v["adoptions"][0].update(downloadBytes="1"),
            lambda v: v["adoptions"][0]["selection"].update(comparisonIdentitySha256=FINGERPRINT),
            lambda v: v["adoptions"].append(v["adoptions"][0]),
            lambda v: v["current"].update(sourceCurrent="true"),
            lambda v: v["current"]["trial"].update(remainingConnections=3),
            lambda v: v["current"]["trial"].pop("usedConnections"),
            lambda v: v.update(nativeAuthenticated=True),
        ]
        for i, mutate in enumerate(mutations):
            bad = json.loads(json.dumps(zero))
            mutate(bad)
            with self.subTest(index=i), self.assertRaises(BridgeContractVerificationError):
                _validate_scoped_f8_transfer(bad, path)

    def test_scoped_cache_requires_explicit_clear_scope_and_frozen_selector(self):
        path = Path("scoped-cache-test.json")
        _validate_scoped_cache_request("clearRuntimeEnhancementTargetCache", {"profileId": "profile-1", "expectedCacheRevision": FINGERPRINT, "all": {}}, path)
        first = {"profileId": "profile-1", "pageSize": 8}
        target = {"kind": "domain", "value": "example.com", "port": 443, "protocol": "tcp", "family": "any"}
        cursor = "recpc1_" + "A" * 32
        for value in ({"first": first}, {"first": first | {"target": target, "pageSize": 2}}, {"pageToken": cursor}):
            _validate_scoped_cache_request("readRuntimeEnhancementTargetCache", value, path)
        for operation, value in (
            ("clearRuntimeEnhancementTargetCache", {"profileId": "profile-1", "expectedCacheRevision": FINGERPRINT}),
            ("clearRuntimeEnhancementTargetCache", {"profileId": "profile-1", "expectedCacheRevision": FINGERPRINT, "all": {"lease": "caller"}}),
            ("clearRuntimeEnhancementTargetCache", {"profileId": "profile-1", "expectedCacheRevision": FINGERPRINT, "all": {}, "target": {"kind": "domain", "value": "example.com", "port": 443, "protocol": "tcp", "family": "any"}}),
            ("readRuntimeEnhancementTargetCache", {"profileId": "profile-1", "limit": 65}),
            ("readRuntimeEnhancementTargetCache", {"profileId": "profile-1", "limit": 1, "offset": 1}),
            ("readRuntimeEnhancementTargetCache", {"profileId": "profile-1", "limit": 1, "offset": 1, "expectedCacheRevision": FINGERPRINT}),
            ("readRuntimeEnhancementTargetCache", {"profileId": "profile-1", "limit": 1, "expectedReadRevision": "bad"}),
            ("readRuntimeEnhancementTargetCache", {"profileId": "profile-1", "limit": 1, "offset": 1, "expectedCacheRevision": FINGERPRINT, "expectedReadRevision": FINGERPRINT}),
            ("readRuntimeEnhancementTargetCache", {}),
            ("readRuntimeEnhancementTargetCache", {"first": None}),
            ("readRuntimeEnhancementTargetCache", {"first": first, "pageToken": cursor}),
            ("readRuntimeEnhancementTargetCache", {"first": first | {"pageSize": 9}}),
            ("readRuntimeEnhancementTargetCache", {"first": first | {"target": target, "pageSize": 3}}),
            ("readRuntimeEnhancementTargetCache", {"first": first | {"profileId": " profile-1"}}),
            ("readRuntimeEnhancementTargetCache", {"first": first | {"minimumStateVersion": {"lineage": "bad", "generation": "1"}}}),
            ("readRuntimeEnhancementTargetCache", {"first": first | {"offset": 1}}),
            ("readRuntimeEnhancementTargetCache", {"pageToken": "recpc1_" + "A" * 31}),
            ("readRuntimeEnhancementTargetCache", {"pageToken": "recps1_" + "A" * 32}),
            ("readRuntimeEnhancementTargetCache", {"pageToken": cursor, "profileId": "profile-1"}),
            ("restoreRuntimeEnhancementTargetCache", {"profileId": "profile-1", "expectedCacheRevision": FINGERPRINT, "snapshotId": FINGERPRINT, "evidence": []}),
        ):
            with self.subTest(operation=operation, value=value), self.assertRaises(BridgeContractVerificationError):
                _validate_scoped_cache_request(operation, value, path)

    def test_scoped_cache_pair_rejects_authority_and_renewed_restore_reference(self):
        folder = Path(__file__).resolve().parents[2] / "contracts/netpilot/v1/testdata"
        operation = "readRuntimeEnhancementTargetCache"
        base = folder / "read_runtime_enhancement_target_cache"
        request = json.loads((base / "minimal.request.json").read_text())
        response = json.loads((base / "minimal.response.json").read_text())
        _validate_scoped_cache_pair(operation, request, response, base, base)
        for change in ({"current": True}, {"lease": "serialized"}, {"nextOffset": 1}, {"cacheRevision": "malformed"}, {"readRevision": "malformed"}, {"snapshotId": "sha256:" + "b" * 64}, {"snapshotUnixMs": str(int(response["completedUnixMs"]) + 1)}, {"complete": False}, {"nextPageToken": "recpc1_" + "A" * 32}, {"offset": 1}, {"selectedTarget": {"kind": "domain", "value": "example.com", "port": 443, "protocol": "tcp", "family": "any"}}, {"savedTargets": [{"kind": "domain", "value": "example.com", "port": 443, "protocol": "tcp", "family": "any"}]}):
            with self.subTest(change=change), self.assertRaises(BridgeContractVerificationError):
                changed = json.loads(json.dumps(response))
                changed["execute"][operation].update(change)
                _validate_scoped_cache_pair(operation, request, changed, base, base)
        operation = "restoreRuntimeEnhancementTargetCache"
        base = folder / "restore_runtime_enhancement_target_cache"
        request = json.loads((base / "minimal.request.json").read_text())
        response = json.loads((base / "minimal.response.json").read_text())
        _validate_scoped_cache_pair(operation, request, response, base, base)
        response["execute"][operation]["result"]["snapshotId"] = "sha256:" + "c" * 64
        with self.assertRaises(BridgeContractVerificationError):
            _validate_scoped_cache_pair(operation, request, response, base, base)

    def test_scoped_cache_row_deadlines_bind_snapshot_not_continuation_completion(self):
        # Detached JSON contract negative, not a produced Native/permission fact.
        base = Path(__file__).resolve().parents[2] / "contracts/netpilot/v1/testdata/read_runtime_enhancement_target_cache"
        operation = "readRuntimeEnhancementTargetCache"
        request = json.loads((base / "minimal.request.json").read_text())
        request["execute"][operation] = {"pageToken": "recpc1_" + "A" * 32}
        response = json.loads((base / "minimal.response.json").read_text())
        response["completedUnixMs"] = "10200"
        row = {"id": FINGERPRINT, "recordId": "egr1:" + "a" * 32,
               "target": {"kind": "domain", "value": "example.com", "port": 443, "protocol": "tcp", "family": "any"},
               "observedAtUnixMs": "9000", "validUntilUnixMs": "10100",
               "source": {"configurationRevision": "config", "catalogIdentitySha256": FINGERPRINT,
                          "recordSha256": FINGERPRINT, "scopeSha256": FINGERPRINT, "ruleSpace": "main",
                          "ruleFingerprint": "fingerprint", "originalAdapter": "Original", "networkContextId": "network", "dnsContextId": "dns",
                          "publication": {"ownerEpoch": "owner", "artifactSha256": FINGERPRINT, "nativeEpoch": str(2**64 - 1), "ruleRevision": "rules", "proxyRevision": "proxies"}},
               "paths": [{"identityKind": "scoped_branch", "candidateIdentity": "candidate", "level": "dial",
                          "path": {"type": "node", "name": "node", "graphGeneration": str(2**64 - 1)},
                          "retainedEventCount": 1, "summary": {"state": "unconfirmed", "unknownCount": 1}}]}
        page = response["execute"][operation]
        page.update(snapshotUnixMs="10000", offset=1, nextOffset=2, totalEntries=2, entries=[row])
        # The row was valid at capture but expired before continuation completed.
        _validate_scoped_cache_pair(operation, request, response, base, base)
        for change in ({"observedAtUnixMs": "10001"}, {"validUntilUnixMs": "10000"}):
            bad = json.loads(json.dumps(response))
            bad["execute"][operation]["entries"][0].update(change)
            with self.subTest(change=change), self.assertRaises(BridgeContractVerificationError):
                _validate_scoped_cache_pair(operation, request, bad, base, base)

    def test_target_recent_result_rejects_unqualified_or_expired_claims(self):
        folder = Path(__file__).resolve().parents[2] / "contracts/netpilot/v1/testdata/read_runtime_target_evidence"
        request = json.loads((folder / "list.request.json").read_text())["execute"]["readRuntimeTargetEvidence"]
        original = json.loads((folder / "list.response.json").read_text())["execute"]["readRuntimeTargetEvidence"]
        _validate_target_read_pair(request, original, folder)
        for change in (
            {"level": "application", "source": "passive", "verificationId": "task:1"},
            {"validUntilUnixMs": original["snapshotUnixMs"]},
            {"observedAtUnixMs": str(int(original["snapshotUnixMs"])+1)},
            {"sameTimeCount": 0}, {"sameTimeCount": 2},
            {"outcome": "failure"}, {"failureCode": "not_a_failure"},
            {"path": {"type": "direct", "name": "wrong", "graphGeneration": "14"}},
        ):
            with self.subTest(change=change), self.assertRaises(BridgeContractVerificationError):
                response = json.loads(json.dumps(original))
                response["items"][0]["target"]["recentResult"].update(change)
                _validate_target_read_pair(request, response, folder)

    def test_source_fingerprint_depends_on_stable_relative_paths_and_bytes(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            contracts = Path(directory)
            first = contracts / "netpilot" / "v1" / "a.proto"
            second = contracts / "netpilot" / "v1" / "b.proto"
            first.parent.mkdir(parents=True)
            first.write_text('syntax = "proto3";\n', encoding="utf-8")
            second.write_text('package example;\n', encoding="utf-8")

            forward = canonical_source_sha256(contracts, (first, second))
            reverse = canonical_source_sha256(contracts, (second, first))
            self.assertEqual(forward, reverse)

            second.write_text('package changed;\n', encoding="utf-8")
            self.assertNotEqual(
                forward,
                canonical_source_sha256(contracts, (first, second)),
            )

    def test_fixture_requires_one_request_kind_and_exact_headers(self) -> None:
        path = self._fixture(
            "valid.request.json",
            {
                "protocolVersion": 1,
                "schemaFingerprint": FINGERPRINT,
                "requestId": "req-1",
                "deadlineUnixMs": "1000",
                "execute": {"listProfiles": {}},
            },
        )
        validate_fixture(path, FINGERPRINT)

        payload = json.loads(path.read_text(encoding="utf-8"))
        payload["cancel"] = {"targetRequestId": "req-0"}
        path.write_text(json.dumps(payload), encoding="utf-8")
        with self.assertRaisesRegex(BridgeContractVerificationError, "exactly one"):
            validate_fixture(path, FINGERPRINT)

    def test_fixture_rejects_stale_nested_fingerprint(self) -> None:
        path = self._fixture(
            "negotiate.request.json",
            {
                "protocolVersion": 1,
                "schemaFingerprint": FINGERPRINT,
                "requestId": "req-1",
                "negotiate": {
                    "supportedProtocolVersions": [1],
                    "schemaFingerprint": "sha256:" + "b" * 64,
                },
            },
        )
        with self.assertRaisesRegex(BridgeContractVerificationError, "nested"):
            validate_fixture(path, FINGERPRINT)

    def test_trace_context_is_optional_and_strict_when_present(self) -> None:
        path = self._fixture(
            "valid.request.json",
            {
                "protocolVersion": 1,
                "schemaFingerprint": FINGERPRINT,
                "requestId": "req-1",
                "deadlineUnixMs": "1000",
                "traceContext": {
                    "traceparent": "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01",
                    "tracestate": "netpilot=android,tenant@vendor=opaque",
                },
                "execute": {"listProfiles": {}},
            },
        )
        validate_fixture(path, FINGERPRINT)

        payload = json.loads(path.read_text(encoding="utf-8"))
        payload["traceContext"]["traceparent"] = (
            "00-00000000000000000000000000000000-00f067aa0ba902b7-01"
        )
        path.write_text(json.dumps(payload), encoding="utf-8")
        with self.assertRaisesRegex(BridgeContractVerificationError, "traceparent"):
            validate_fixture(path, FINGERPRINT)

        payload["traceContext"]["traceparent"] = (
            "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01"
        )
        payload["traceContext"]["tracestate"] = "duplicate=one,duplicate=two"
        path.write_text(json.dumps(payload), encoding="utf-8")
        with self.assertRaisesRegex(BridgeContractVerificationError, "tracestate"):
            validate_fixture(path, FINGERPRINT)

    def test_paired_fixtures_must_preserve_trace_id(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            request = root / "paired.request.json"
            response = root / "paired.response.json"
            request.write_text(
                json.dumps(
                    {
                        "requestId": "req-1",
                        "traceContext": {
                            "traceparent": "00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01",
                        },
                    }
                ),
                encoding="utf-8",
            )
            response.write_text(
                json.dumps(
                    {
                        "requestId": "req-1",
                        "traceContext": {
                            "traceparent": "00-4bf92f3577b34da6a3ce929d0e0e4736-a2fb4a1d1a96d312-01",
                        },
                    }
                ),
                encoding="utf-8",
            )
            validate_fixture_trace_correlation((request, response))

            payload = json.loads(response.read_text(encoding="utf-8"))
            payload["traceContext"]["traceparent"] = (
                "00-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa-a2fb4a1d1a96d312-01"
            )
            response.write_text(json.dumps(payload), encoding="utf-8")
            with self.assertRaisesRegex(BridgeContractVerificationError, "trace ID"):
                validate_fixture_trace_correlation((request, response))

    def test_update_rewrites_all_fingerprints_and_sorts_json(self) -> None:
        path = self._fixture(
            "negotiate.response.json",
            {
                "schemaFingerprint": "old",
                "requestId": "req-1",
                "protocolVersion": 1,
                "negotiate": {"schemaFingerprint": "old"},
            },
        )
        update_fixture_fingerprint(path, FINGERPRINT)
        payload = json.loads(path.read_text(encoding="utf-8"))
        self.assertEqual(FINGERPRINT, payload["schemaFingerprint"])
        self.assertEqual(FINGERPRINT, payload["negotiate"]["schemaFingerprint"])
        self.assertTrue(path.read_text(encoding="utf-8").endswith("\n"))

    def test_structured_error_requires_code_and_origin(self) -> None:
        path = self._fixture(
            "error.response.json",
            {
                "protocolVersion": 1,
                "schemaFingerprint": FINGERPRINT,
                "requestId": "req-1",
                "completedUnixMs": "1000",
                "error": {"message": "bad"},
            },
        )
        with self.assertRaisesRegex(BridgeContractVerificationError, "structured error"):
            validate_fixture(path, FINGERPRINT)

    def test_mutation_request_requires_an_operation_bound_ref(self) -> None:
        descriptor = self._profile_content_descriptor()
        path = self._fixture(
            "save.request.json",
            self._request_envelope(
                "req-save",
                {
                    "saveProfile": {
                        "sourceName": "a.yaml",
                        "contentDescriptor": descriptor,
                    }
                },
                profile_content_lease=self._profile_content_lease(descriptor),
            ),
        )
        with self.assertRaisesRegex(BridgeContractVerificationError, "no mutationRef"):
            validate_fixture(path, FINGERPRINT)

        payload = json.loads(path.read_text(encoding="utf-8"))
        payload["mutationRef"] = self._mutation_ref("OPERATION_DELETE_PROFILE")
        path.write_text(json.dumps(payload), encoding="utf-8")
        with self.assertRaisesRegex(
            BridgeContractVerificationError, "does not match the execute operation"
        ):
            validate_fixture(path, FINGERPRINT)

    def test_runtime_mutation_requires_an_operation_bound_ref_and_compact_receipt(self) -> None:
        request_body = {
            "profileId": "profile-1",
            "policy": {
                "enabled": True,
                "candidatePaths": [{"type": "PATH_TYPE_DIRECT"}],
                "strategy": "RUNTIME_STRATEGY_BALANCED",
                "logLevel": "RUNTIME_LOG_LEVEL_INFO",
                "cacheTtlSeconds": "604800",
                "suspectThreshold": 2,
                "probeTimeoutMs": 5000,
                "probeExpected": "auto",
                "bandwidthBytes": "524288",
            },
        }
        request = self._fixture(
            "runtime-policy.request.json",
            self._request_envelope(
                "req-runtime-policy",
                {"upsertRuntimePolicy": request_body},
            ),
        )
        with self.assertRaisesRegex(BridgeContractVerificationError, "no mutationRef"):
            validate_fixture(request, FINGERPRINT)

        mutation_ref = self._mutation_ref("OPERATION_UPSERT_RUNTIME_POLICY")
        request_payload = json.loads(request.read_text(encoding="utf-8"))
        request_payload["mutationRef"] = mutation_ref
        request.write_text(json.dumps(request_payload), encoding="utf-8")
        validate_fixture(request, FINGERPRINT)

        response = self._fixture(
            "runtime-policy.response.json",
            self._response_envelope(
                "req-runtime-policy",
                {
                    "upsertRuntimePolicy": {
                        "profileId": "profile-1",
                        "mutation": self._receipt(mutation_ref),
                    }
                },
            ),
        )
        validate_fixture_pair_semantics((request, response))

        response_payload = json.loads(response.read_text(encoding="utf-8"))
        response_payload["execute"]["upsertRuntimePolicy"]["runtimeConfig"] = {}
        response.write_text(json.dumps(response_payload), encoding="utf-8")
        with self.assertRaisesRegex(
            BridgeContractVerificationError, "only profileId and mutation"
        ):
            validate_fixture_pair_semantics((request, response))

    def test_host_command_requires_durable_ref_and_correlated_receipt(self) -> None:
        ref = self._mutation_ref("OPERATION_START_TUNNEL")
        request = self._fixture(
            "start.request.json",
            self._request_envelope(
                "req-start",
                {
                    "startTunnel": {
                        "profileId": "profile-1",
                        "smartRouting": True,
                        "expectedTunnel": {"absent": True},
                        "expectedHostStateVersion": {
                            "lineage": "h1:" + "1" * 32,
                            "generation": "1",
                        },
                    }
                },
                mutation_ref=ref,
            ),
        )
        response = self._fixture(
            "start.response.json",
            self._response_envelope(
                "req-start",
                {
                    "startTunnel": {
                        "command": {
                            "ref": ref,
                            "state": "MUTATION_STATE_COMMITTED",
                            "phase": "HOST_COMMAND_PHASE_SETTLED",
                            "updatedUnixMs": "1500",
                            "terminalUnixMs": "1500",
                        },
                        "tunnel": self._tunnel_status(),
                    }
                },
            ),
        )

        validate_fixture(request, FINGERPRINT)
        validate_fixture_pair_semantics((request, response))

        payload = json.loads(response.read_text(encoding="utf-8"))
        payload["execute"]["startTunnel"]["tunnel"] = {}
        response.write_text(json.dumps(payload), encoding="utf-8")
        with self.assertRaisesRegex(
            BridgeContractVerificationError, "only lifecycle and runtime"
        ):
            validate_fixture_pair_semantics((request, response))

        payload["execute"]["startTunnel"]["tunnel"] = self._tunnel_status()
        payload["execute"]["startTunnel"]["command"]["phase"] = (
            "HOST_COMMAND_PHASE_DISPATCHED"
        )
        response.write_text(json.dumps(payload), encoding="utf-8")
        with self.assertRaisesRegex(
            BridgeContractVerificationError, "terminal metadata"
        ):
            validate_fixture_pair_semantics((request, response))

    def test_runtime_rule_mutation_requires_explicit_create_or_update(self) -> None:
        mutation_ref = self._mutation_ref("OPERATION_UPSERT_RULE_OVERLAY")
        path = self._fixture(
            "runtime-rule.request.json",
            self._request_envelope(
                "req-runtime-rule",
                {"upsertRuleOverlay": {"profileId": "profile-1"}},
                mutation_ref=mutation_ref,
            ),
        )
        with self.assertRaisesRegex(BridgeContractVerificationError, "exactly one"):
            validate_fixture(path, FINGERPRINT)

        payload = json.loads(path.read_text(encoding="utf-8"))
        payload["execute"]["upsertRuleOverlay"]["create"] = {
            "enabled": True,
            "kind": "RUNTIME_MATCH_KIND_DOMAIN_SUFFIX",
            "value": "example.com",
            "candidatePaths": [{"type": "PATH_TYPE_DIRECT"}],
            "strategy": "RUNTIME_STRATEGY_MANUAL_ORDER",
            "cacheTtlSeconds": "604800",
        }
        validate_payload = json.dumps(payload)
        path.write_text(validate_payload, encoding="utf-8")
        validate_fixture(path, FINGERPRINT)

        payload["execute"]["upsertRuleOverlay"]["update"] = {
            "ruleId": "rule-1",
            "rule": payload["execute"]["upsertRuleOverlay"]["create"],
        }
        path.write_text(json.dumps(payload), encoding="utf-8")
        with self.assertRaisesRegex(BridgeContractVerificationError, "exactly one"):
            validate_fixture(path, FINGERPRINT)

        del payload["execute"]["upsertRuleOverlay"]["create"]
        path.write_text(json.dumps(payload), encoding="utf-8")
        validate_fixture(path, FINGERPRINT)

    def test_clear_decision_cache_requires_explicit_nonempty_scope(self) -> None:
        mutation_ref = self._mutation_ref("OPERATION_CLEAR_DECISION_CACHE")
        path = self._fixture(
            "clear-cache.request.json",
            self._request_envelope(
                "req-clear-cache",
                {"clearDecisionCache": {"profileId": "profile-1"}},
                mutation_ref=mutation_ref,
            ),
        )
        with self.assertRaisesRegex(BridgeContractVerificationError, "exactly one"):
            validate_fixture(path, FINGERPRINT)

        payload = json.loads(path.read_text(encoding="utf-8"))
        payload["execute"]["clearDecisionCache"]["match"] = {
            "matchKind": "RUNTIME_MATCH_KIND_DOMAIN",
            "matchValue": "",
        }
        path.write_text(json.dumps(payload), encoding="utf-8")
        with self.assertRaisesRegex(BridgeContractVerificationError, "non-empty"):
            validate_fixture(path, FINGERPRINT)

        payload["execute"]["clearDecisionCache"]["match"]["matchValue"] = "example.com"
        path.write_text(json.dumps(payload), encoding="utf-8")
        validate_fixture(path, FINGERPRINT)

        payload["execute"]["clearDecisionCache"]["all"] = {}
        path.write_text(json.dumps(payload), encoding="utf-8")
        with self.assertRaisesRegex(BridgeContractVerificationError, "exactly one"):
            validate_fixture(path, FINGERPRINT)

        del payload["execute"]["clearDecisionCache"]["match"]
        path.write_text(json.dumps(payload), encoding="utf-8")
        validate_fixture(path, FINGERPRINT)

    def test_restore_decision_cache_accepts_only_a_core_change_reference(self) -> None:
        mutation_ref = self._mutation_ref("OPERATION_RESTORE_DECISION_CACHE")
        path = self._fixture(
            "restore-cache.request.json",
            self._request_envelope(
                "req-restore-cache",
                {
                    "restoreDecisionCache": {
                        "profileId": "profile-1",
                        "runtimeChangeId": "change-1",
                        "decisionCache": {"id": "client-injected"},
                    }
                },
                mutation_ref=mutation_ref,
            ),
        )
        with self.assertRaisesRegex(BridgeContractVerificationError, "only"):
            validate_fixture(path, FINGERPRINT)

        payload = json.loads(path.read_text(encoding="utf-8"))
        del payload["execute"]["restoreDecisionCache"]["decisionCache"]
        path.write_text(json.dumps(payload), encoding="utf-8")
        validate_fixture(path, FINGERPRINT)

    def test_paired_mutation_requires_the_same_committed_receipt(self) -> None:
        request_ref = self._mutation_ref("OPERATION_SAVE_PROFILE")
        response_ref = self._mutation_ref(
            "OPERATION_SAVE_PROFILE", nonce="2" * 32
        )
        descriptor = self._profile_content_descriptor()
        request = self._fixture(
            "save.request.json",
            self._request_envelope(
                "req-save",
                {
                    "saveProfile": {
                        "sourceName": "a.yaml",
                        "contentDescriptor": descriptor,
                    }
                },
                mutation_ref=request_ref,
                profile_content_lease=self._profile_content_lease(descriptor),
            ),
        )
        response = self._fixture(
            "save.response.json",
            self._response_envelope(
                "req-save",
                {
                    "saveProfile": {
                        "profileId": "profile-1",
                        "mutation": self._receipt(response_ref),
                    }
                },
            ),
        )

        with self.assertRaisesRegex(
            BridgeContractVerificationError, "does not match the request mutation ref"
        ):
            validate_fixture_pair_semantics((request, response))

    def test_paired_mutation_response_uses_only_profile_id_and_receipt(self) -> None:
        mutation_ref = self._mutation_ref("OPERATION_ACTIVATE_PROFILE")
        request = self._fixture(
            "activate.request.json",
            self._request_envelope(
                "req-activate",
                {"activateProfile": {"profileId": "profile-1"}},
                mutation_ref=mutation_ref,
            ),
        )
        response = self._fixture(
            "activate.response.json",
            self._response_envelope(
                "req-activate",
                {
                    "activateProfile": {
                        "record": {"profile": {"id": "profile-1"}},
                        "mutation": self._receipt(mutation_ref),
                    }
                },
            ),
        )

        with self.assertRaisesRegex(
            BridgeContractVerificationError, "only profileId and mutation"
        ):
            validate_fixture_pair_semantics((request, response))

        response_payload = json.loads(response.read_text(encoding="utf-8"))
        response_payload["execute"]["activateProfile"] = {
            "profileId": "profile-other",
            "mutation": self._receipt(mutation_ref),
        }
        response.write_text(json.dumps(response_payload), encoding="utf-8")
        with self.assertRaisesRegex(
            BridgeContractVerificationError, "profileId does not match"
        ):
            validate_fixture_pair_semantics((request, response))

        response_payload["execute"]["activateProfile"]["profileId"] = "profile-1"
        response.write_text(json.dumps(response_payload), encoding="utf-8")
        validate_fixture_pair_semantics((request, response))

    def test_paired_query_response_contains_no_committed_business_result(self) -> None:
        mutation_ref = self._mutation_ref("OPERATION_DELETE_PROFILE")
        request = self._fixture(
            "query.request.json",
            self._request_envelope(
                "req-query", {"queryMutation": {"ref": mutation_ref}}
            ),
        )
        response = self._fixture(
            "query.response.json",
            self._response_envelope(
                "req-query",
                {
                    "queryMutation": {
                        "receipt": self._receipt(mutation_ref),
                        "saveProfile": {"id": "wrong-result"},
                    }
                },
            ),
        )

        with self.assertRaisesRegex(
            BridgeContractVerificationError, "only receipt committedProfileId and terminalError"
        ):
            validate_fixture_pair_semantics((request, response))

        response_payload = json.loads(response.read_text(encoding="utf-8"))
        del response_payload["execute"]["queryMutation"]["saveProfile"]
        response_payload["execute"]["queryMutation"]["committedProfileId"] = (
            "profile-1"
        )
        response.write_text(json.dumps(response_payload), encoding="utf-8")
        validate_fixture_pair_semantics((request, response))

    def test_paired_rejected_query_requires_terminal_error(self) -> None:
        mutation_ref = self._mutation_ref("OPERATION_RENAME_PROFILE")
        request = self._fixture(
            "query.request.json",
            self._request_envelope(
                "req-query", {"queryMutation": {"ref": mutation_ref}}
            ),
        )
        response = self._fixture(
            "query.response.json",
            self._response_envelope(
                "req-query",
                {
                    "queryMutation": {
                        "receipt": self._receipt(
                            mutation_ref,
                            state="MUTATION_STATE_REJECTED_TERMINAL",
                        )
                    }
                },
            ),
        )

        with self.assertRaisesRegex(
            BridgeContractVerificationError, "has no terminalError"
        ):
            validate_fixture_pair_semantics((request, response))

        response_payload = json.loads(response.read_text(encoding="utf-8"))
        response_payload["execute"]["queryMutation"]["terminalError"] = {
            "code": "ERROR_CODE_INVALID_ARGUMENT",
            "origin": "ERROR_ORIGIN_CORE",
            "message": "invalid mutation",
        }
        response.write_text(json.dumps(response_payload), encoding="utf-8")
        validate_fixture_pair_semantics((request, response))

        response_payload["execute"]["queryMutation"]["receipt"]["state"] = (
            "MUTATION_STATE_COMMITTED"
        )
        response_payload["execute"]["queryMutation"]["committedProfileId"] = (
            "profile-1"
        )
        response.write_text(json.dumps(response_payload), encoding="utf-8")
        with self.assertRaisesRegex(
            BridgeContractVerificationError, "unexpectedly has terminalError"
        ):
            validate_fixture_pair_semantics((request, response))

    def test_paired_list_mutations_enforces_the_requested_state_filter(self) -> None:
        mutation_ref = self._mutation_ref("OPERATION_SAVE_PROFILE")
        request = self._fixture(
            "list.request.json",
            self._request_envelope(
                "req-list",
                {
                    "listMutations": {
                        "states": ["MUTATION_STATE_RESERVED"],
                        "pageSize": 64,
                    }
                },
            ),
        )
        response = self._fixture(
            "list.response.json",
            self._response_envelope(
                "req-list",
                {
                    "listMutations": {
                        "mutations": [self._receipt(mutation_ref)],
                        "dedupeFloorUnixMs": "1",
                        "snapshotVersion": self._state_version(2),
                        "snapshotUnixMs": "1500",
                    }
                },
            ),
        )

        with self.assertRaisesRegex(
            BridgeContractVerificationError, "outside the request filter"
        ):
            validate_fixture_pair_semantics((request, response))

        request_payload = json.loads(request.read_text(encoding="utf-8"))
        request_payload["execute"]["listMutations"]["states"] = [
            "MUTATION_STATE_COMMITTED"
        ]
        request.write_text(json.dumps(request_payload), encoding="utf-8")
        validate_fixture_pair_semantics((request, response))

    def test_tunnel_status_requires_lifecycle_runtime_and_artifact_apply(self) -> None:
        request = self._fixture(
            "tunnel.request.json",
            self._request_envelope("req-tunnel", {"getTunnelStatus": {}}),
        )
        target = self._state_version(41)
        host_state = {
            "lineage": "h1:" + "1" * 32,
            "generation": "41",
        }
        session = {
            "session": {
                "ref": {
                    "opaqueId": "b" * 64,
                    "generation": "9",
                },
                "revision": "3",
                "updatedUnixMs": "1735689599900",
            }
        }
        artifact = {
            "configSha256": "a" * 64,
            "sourceStateVersion": target,
            "smartRouting": True,
        }
        response = self._fixture(
            "tunnel.response.json",
            self._response_envelope(
                "req-tunnel",
                {
                    "getTunnelStatus": {
                        "lifecycle": {
                            "state": "TUNNEL_LIFECYCLE_STATE_RUNNING",
                            "session": session,
                            "hostStateVersion": host_state,
                            "artifactApply": {
                                "state": "TUNNEL_ARTIFACT_APPLY_STATE_APPLIED",
                                "targetCoreStateVersion": target,
                                "appliedCoreStateVersion": target,
                                "desiredArtifact": artifact,
                                "appliedArtifact": artifact,
                                "recoveryRequired": False,
                            },
                        },
                        "runtime": {
                            "hostRuntimeActive": True,
                            "transition": {
                                "phase": "TUNNEL_TRANSITION_PHASE_IDLE"
                            },
                        },
                    }
                },
            ),
        )
        validate_fixture_pair_semantics((request, response))

        response_payload = json.loads(response.read_text(encoding="utf-8"))
        response_payload["execute"]["getTunnelStatus"] = {
            "runtimeApply": {"state": "RUNTIME_APPLY_STATE_NOT_REQUIRED"}
        }
        response.write_text(json.dumps(response_payload), encoding="utf-8")
        with self.assertRaisesRegex(
            BridgeContractVerificationError, "only lifecycle and runtime"
        ):
            validate_fixture_pair_semantics((request, response))

        invalid_outcomes = (
            ({}, "missing or unsupported"),
            (
                {"state": "TUNNEL_ARTIFACT_APPLY_STATE_UNSPECIFIED"},
                "missing or unsupported",
            ),
            (
                {
                    "state": "TUNNEL_ARTIFACT_APPLY_STATE_PENDING",
                    "targetCoreStateVersion": self._state_version(0),
                },
                "must be positive",
            ),
            (
                {
                    "state": "TUNNEL_ARTIFACT_APPLY_STATE_PENDING",
                    "targetCoreStateVersion": self._state_version(41),
                    "appliedCoreStateVersion": self._state_version(41),
                },
                "must be below target",
            ),
            (
                {
                    "state": "TUNNEL_ARTIFACT_APPLY_STATE_APPLIED",
                    "targetCoreStateVersion": self._state_version(41),
                    "appliedCoreStateVersion": self._state_version(40),
                },
                "requires one exact desired/applied artifact",
            ),
            (
                {
                    "state": "TUNNEL_ARTIFACT_APPLY_STATE_APPLIED",
                    "targetCoreStateVersion": self._state_version(41),
                    "appliedCoreStateVersion": self._state_version(41),
                },
                "requires one exact desired/applied artifact",
            ),
            (
                {
                    "state": "TUNNEL_ARTIFACT_APPLY_STATE_PENDING",
                    "targetCoreStateVersion": self._state_version(41),
                    "failure": {
                        "code": "ERROR_CODE_UNAVAILABLE",
                        "origin": "ERROR_ORIGIN_PLATFORM_HOST",
                        "message": "temporary native apply failure",
                        "retryable": False,
                    },
                },
                "must be explicitly retryable",
            ),
            (
                {
                    "state": "TUNNEL_ARTIFACT_APPLY_STATE_FAILED",
                    "targetCoreStateVersion": self._state_version(41),
                },
                "requires a structured failure",
            ),
            (
                {
                    "state": "TUNNEL_ARTIFACT_APPLY_STATE_NOT_REQUIRED",
                    "appliedCoreStateVersion": self._state_version(41),
                },
                "optional target",
            ),
            (
                {
                    "state": "TUNNEL_ARTIFACT_APPLY_STATE_NOT_REQUIRED",
                    "targetCoreStateVersion": self._state_version(0),
                },
                "must be positive",
            ),
            (
                {
                    "state": "TUNNEL_ARTIFACT_APPLY_STATE_PENDING",
                    "targetCoreStateVersion": self._state_version(41),
                    "desiredArtifact": {
                        "configSha256": "a" * 64,
                        "sourceStateVersion": self._state_version(40),
                    },
                },
                "must target targetCoreStateVersion",
            ),
        )
        for outcome, error_pattern in invalid_outcomes:
            with self.subTest(outcome=outcome):
                outcome = {"recoveryRequired": False, **outcome}
                response_payload["execute"]["getTunnelStatus"] = {
                    "lifecycle": {
                        "state": "TUNNEL_LIFECYCLE_STATE_RUNNING",
                        "session": session,
                        "hostStateVersion": host_state,
                        "artifactApply": outcome,
                    },
                    "runtime": {
                        "transition": {
                            "phase": "TUNNEL_TRANSITION_PHASE_IDLE"
                        }
                    },
                }
                response.write_text(json.dumps(response_payload), encoding="utf-8")
                with self.assertRaisesRegex(
                    BridgeContractVerificationError, error_pattern
                ):
                    validate_fixture_pair_semantics((request, response))

        cleanup_failure = {
            "code": "ERROR_CODE_FAILED_PRECONDITION",
            "origin": "ERROR_ORIGIN_PLATFORM_HOST",
            "message": "native cleanup outcome requires recovery",
            "retryable": False,
        }
        response_payload["execute"]["getTunnelStatus"] = {
            "lifecycle": {
                "state": "TUNNEL_LIFECYCLE_STATE_FAILED",
                "session": session,
                "hostStateVersion": host_state,
                "artifactApply": {
                    "state": "TUNNEL_ARTIFACT_APPLY_STATE_FAILED",
                    "targetCoreStateVersion": target,
                    "appliedCoreStateVersion": target,
                    "failure": cleanup_failure,
                    "recoveryRequired": True,
                },
                "failure": cleanup_failure,
            },
            "runtime": {
                "transition": {"phase": "TUNNEL_TRANSITION_PHASE_IDLE"}
            },
        }
        response.write_text(json.dumps(response_payload), encoding="utf-8")
        validate_fixture_pair_semantics((request, response))

        previous = self._state_version(40)
        previous_artifact = {
            "configSha256": "b" * 64,
            "sourceStateVersion": previous,
            "smartRouting": False,
        }
        response_payload["execute"]["getTunnelStatus"] = {
            "lifecycle": {
                "state": "TUNNEL_LIFECYCLE_STATE_STARTING",
                "session": session,
                "hostStateVersion": host_state,
                "artifactApply": {
                    "state": "TUNNEL_ARTIFACT_APPLY_STATE_PENDING",
                    "targetCoreStateVersion": target,
                    "appliedCoreStateVersion": previous,
                    "appliedArtifact": previous_artifact,
                    "failure": {
                        "code": "ERROR_CODE_UNAVAILABLE",
                        "origin": "ERROR_ORIGIN_PLATFORM_HOST",
                        "message": "temporary native apply failure",
                        "retryable": True,
                    },
                    "recoveryRequired": False,
                },
            },
            "runtime": {
                "transition": {"phase": "TUNNEL_TRANSITION_PHASE_STARTING_RUNTIME"}
            },
        }
        response.write_text(json.dumps(response_payload), encoding="utf-8")
        validate_fixture_pair_semantics((request, response))

        response_payload["execute"]["getTunnelStatus"] = {
            "lifecycle": {
                "state": "TUNNEL_LIFECYCLE_STATE_STOPPED",
                "session": {"absent": True},
                "hostStateVersion": host_state,
                "artifactApply": {
                    "state": "TUNNEL_ARTIFACT_APPLY_STATE_NOT_REQUIRED",
                    "targetCoreStateVersion": self._state_version(41),
                    "recoveryRequired": False,
                },
            },
            "runtime": {
                "transition": {"phase": "TUNNEL_TRANSITION_PHASE_IDLE"}
            },
        }
        response.write_text(json.dumps(response_payload), encoding="utf-8")
        validate_fixture_pair_semantics((request, response))

        artifact_apply = response_payload["execute"]["getTunnelStatus"]["lifecycle"][
            "artifactApply"
        ]
        del artifact_apply["recoveryRequired"]
        response.write_text(json.dumps(response_payload), encoding="utf-8")
        with self.assertRaisesRegex(
            BridgeContractVerificationError, "recoveryRequired must be present"
        ):
            validate_fixture_pair_semantics((request, response))
        artifact_apply["recoveryRequired"] = False

        del response_payload["execute"]["getTunnelStatus"]["lifecycle"]["session"]
        response.write_text(json.dumps(response_payload), encoding="utf-8")
        with self.assertRaisesRegex(
            BridgeContractVerificationError, "must contain state, session"
        ):
            validate_fixture_pair_semantics((request, response))

        response_payload["execute"]["getTunnelStatus"]["lifecycle"]["session"] = {
            "absent": True
        }
        del response_payload["execute"]["getTunnelStatus"]["runtime"]["transition"]
        response.write_text(json.dumps(response_payload), encoding="utf-8")
        with self.assertRaisesRegex(
            BridgeContractVerificationError, "runtime.transition"
        ):
            validate_fixture_pair_semantics((request, response))

    def test_host_snapshot_enforces_one_bounded_atomic_durable_view(self) -> None:
        fixture_root = (
            Path(__file__).resolve().parents[2]
            / "contracts/netpilot/v1/testdata/host_snapshot"
        )
        request_payload = json.loads(
            (fixture_root / "minimal.request.json").read_text(encoding="utf-8")
        )
        baseline_response = json.loads(
            (fixture_root / "minimal.response.json").read_text(encoding="utf-8")
        )

        def validate(response_payload: dict[str, object]) -> None:
            with tempfile.TemporaryDirectory() as directory:
                request = Path(directory) / "host-snapshot.request.json"
                response = Path(directory) / "host-snapshot.response.json"
                request.write_text(json.dumps(request_payload), encoding="utf-8")
                response.write_text(json.dumps(response_payload), encoding="utf-8")
                validate_fixture_pair_semantics((request, response))

        validate(baseline_response)

        mixed_version = json.loads(json.dumps(baseline_response))
        mixed_version["execute"]["getHostSnapshot"]["durable"]["tunnelLifecycle"][
            "hostStateVersion"
        ]["generation"] = "15"
        with self.assertRaisesRegex(
            BridgeContractVerificationError,
            "mixes durable HostStateVersion",
        ):
            validate(mixed_version)

        terminal = json.loads(json.dumps(baseline_response))
        command = terminal["execute"]["getHostSnapshot"]["durable"][
            "nonterminalPublicCommands"
        ][0]
        command["state"] = "MUTATION_STATE_COMMITTED"
        command["phase"] = "HOST_COMMAND_PHASE_SETTLED"
        command["terminalUnixMs"] = command["updatedUnixMs"]
        with self.assertRaisesRegex(BridgeContractVerificationError, "not non-terminal"):
            validate(terminal)

        internal = json.loads(json.dumps(baseline_response))
        internal["execute"]["getHostSnapshot"]["durable"][
            "nonterminalPublicCommands"
        ][0]["ref"]["operation"] = "OPERATION_SAVE_PROFILE"
        with self.assertRaisesRegex(BridgeContractVerificationError, "not a public Host command"):
            validate(internal)

        replayed = json.loads(json.dumps(baseline_response))
        replayed["execute"]["getHostSnapshot"]["durable"][
            "nonterminalPublicCommands"
        ][0]["replayed"] = True
        with self.assertRaisesRegex(BridgeContractVerificationError, "must not be replayed"):
            validate(replayed)

        duplicate = json.loads(json.dumps(baseline_response))
        commands = duplicate["execute"]["getHostSnapshot"]["durable"][
            "nonterminalPublicCommands"
        ]
        commands.append(json.loads(json.dumps(commands[0])))
        with self.assertRaisesRegex(BridgeContractVerificationError, "duplicate command"):
            validate(duplicate)

        oversized = json.loads(json.dumps(baseline_response))
        command = oversized["execute"]["getHostSnapshot"]["durable"][
            "nonterminalPublicCommands"
        ][0]
        oversized["execute"]["getHostSnapshot"]["durable"][
            "nonterminalPublicCommands"
        ] = [json.loads(json.dumps(command)) for _ in range(257)]
        with self.assertRaisesRegex(BridgeContractVerificationError, "exceeds 256"):
            validate(oversized)

        missing_section = json.loads(json.dumps(baseline_response))
        del missing_section["execute"]["getHostSnapshot"]["durable"][
            "capturedUnixMs"
        ]
        with self.assertRaisesRegex(BridgeContractVerificationError, "may contain only"):
            validate(missing_section)

    def test_host_diagnostics_uses_presence_aware_typed_sections(self) -> None:
        request = self._fixture(
            "host-diagnostics.request.json",
            self._request_envelope("req-host-diagnostics", {"getHostDiagnostics": {}}),
        )
        response = self._fixture(
            "host-diagnostics.response.json",
            self._response_envelope(
                "req-host-diagnostics",
                {
                    "getHostDiagnostics": {
                        "diagnostics": {
                            "app": {"versionName": "1.0.0"},
                            "observedUnixMs": "1735689600000",
                        }
                    }
                },
            ),
        )
        validate_fixture_pair_semantics((request, response))

        payload = json.loads(response.read_text(encoding="utf-8"))
        payload["execute"]["getHostDiagnostics"]["diagnostics"] = {
            "ui": {
                "telemetryOwner": {
                    "state": "UI_TELEMETRY_OWNER_STATE_POISONED",
                    "ownerGeneration": "7",
                    "activeClaimId": "9",
                    "lastTerminal": (
                        "UI_TELEMETRY_TERMINAL_KIND_"
                        "RUNNING_DEADLINE_EXCEEDED_OUTCOME_UNKNOWN"
                    ),
                    "runningTimeoutCount": "1",
                    "laneRotationCount": "1",
                }
            }
        }
        response.write_text(json.dumps(payload), encoding="utf-8")
        validate_fixture_pair_semantics((request, response))

        payload["execute"]["getHostDiagnostics"]["diagnostics"]["ui"][
            "telemetryOwner"
        ]["state"] = "UI_TELEMETRY_OWNER_STATE_UNSPECIFIED"
        response.write_text(json.dumps(payload), encoding="utf-8")
        with self.assertRaisesRegex(
            BridgeContractVerificationError, "telemetryOwner is malformed"
        ):
            validate_fixture_pair_semantics((request, response))

        payload["execute"]["getHostDiagnostics"]["diagnostics"]["ui"][
            "telemetryOwner"
        ]["state"] = "UI_TELEMETRY_OWNER_STATE_OPEN"
        payload["execute"]["getHostDiagnostics"]["diagnostics"]["ui"][
            "telemetryOwner"
        ]["lastTerminal"] = "UI_TELEMETRY_TERMINAL_KIND_UNKNOWN_FUTURE_VALUE"
        response.write_text(json.dumps(payload), encoding="utf-8")
        with self.assertRaisesRegex(
            BridgeContractVerificationError, "lastTerminal is malformed"
        ):
            validate_fixture_pair_semantics((request, response))

        payload["execute"]["getHostDiagnostics"]["diagnostics"] = {
            "collectionIssues": [
                {
                    "section": "HOST_DIAGNOSTIC_SECTION_UI",
                    "code": "ERROR_CODE_UNAVAILABLE",
                    "message": "UI observation is unavailable",
                    "retryable": True,
                }
            ]
        }
        response.write_text(json.dumps(payload), encoding="utf-8")
        validate_fixture_pair_semantics((request, response))

        payload["execute"]["getHostDiagnostics"]["diagnostics"] = {
            "entries": {"app_version": {"stringValue": "1.0.0"}}
        }
        response.write_text(json.dumps(payload), encoding="utf-8")
        with self.assertRaisesRegex(
            BridgeContractVerificationError, "typed presence-aware sections"
        ):
            validate_fixture_pair_semantics((request, response))

    def test_ui_telemetry_requires_sequence_and_consistent_lane_receipt(self) -> None:
        heartbeat = self._heartbeat_request()
        request = self._fixture(
            "heartbeat.request.json",
            self._request_envelope("req-heartbeat", {"reportUiHeartbeat": heartbeat}),
        )
        validate_fixture(request, FINGERPRINT)

        payload = json.loads(request.read_text(encoding="utf-8"))
        del payload["execute"]["reportUiHeartbeat"]["sequence"]
        request.write_text(json.dumps(payload), encoding="utf-8")
        with self.assertRaisesRegex(BridgeContractVerificationError, "may contain only"):
            validate_fixture(request, FINGERPRINT)

        legacy_heartbeat = dict(heartbeat)
        legacy_heartbeat["tunnelState"] = "TUNNEL_STATE_RUNNING"
        payload["execute"]["reportUiHeartbeat"] = legacy_heartbeat
        request.write_text(json.dumps(payload), encoding="utf-8")
        with self.assertRaisesRegex(
            BridgeContractVerificationError, "tunnelState must be non-unspecified"
        ):
            validate_fixture(request, FINGERPRINT)

        payload["execute"]["reportUiHeartbeat"] = heartbeat
        request.write_text(json.dumps(payload), encoding="utf-8")
        response = self._fixture(
            "heartbeat.response.json",
            self._response_envelope(
                "req-heartbeat",
                {
                    "reportUiHeartbeat": {
                        "receipt": {
                            "sessionId": "session-1",
                            "acceptedSequence": "1",
                            "disposition": "UI_TELEMETRY_DISPOSITION_ACCEPTED",
                            "durableSequence": "1",
                            "acceptedUnixMs": "1500",
                        }
                    }
                },
            ),
        )
        with self.assertRaisesRegex(BridgeContractVerificationError, "durableSequence"):
            validate_fixture_pair_semantics((request, response))
        response_payload = json.loads(response.read_text(encoding="utf-8"))
        del response_payload["execute"]["reportUiHeartbeat"]["receipt"]["durableSequence"]
        response.write_text(json.dumps(response_payload), encoding="utf-8")
        validate_fixture_pair_semantics((request, response))

    def test_probe_paths_rejects_legacy_path_override_and_unbounded_budget(self) -> None:
        body = {
            "profileId": "profile-1",
            "url": "https://example.com/generate_204",
            "timeoutMs": 5000,
            "expected": "204",
            "recordSamples": True,
            "maxPaths": 0,
        }
        request = self._fixture(
            "probe.request.json",
            self._request_envelope("req-probe", {"probePaths": body}),
        )
        with self.assertRaisesRegex(BridgeContractVerificationError, "outside 1..64"):
            validate_fixture(request, FINGERPRINT)
        body["maxPaths"] = 16
        body["paths"] = [{"type": "PATH_TYPE_DIRECT"}]
        request.write_text(
            json.dumps(self._request_envelope("req-probe", {"probePaths": body})),
            encoding="utf-8",
        )
        with self.assertRaisesRegex(BridgeContractVerificationError, "may contain only"):
            validate_fixture(request, FINGERPRINT)
        del body["paths"]
        request.write_text(
            json.dumps(self._request_envelope("req-probe", {"probePaths": body})),
            encoding="utf-8",
        )
        validate_fixture(request, FINGERPRINT)

    def test_activity_ref_binds_operation_number_timestamps_and_intent(self) -> None:
        intent = b'{"destination":"SETTINGS_DESTINATION_BATTERY_OPTIMIZATION"}'
        ref = self._activity_ref(
            208,
            "OPERATION_OPEN_APP_SETTINGS",
            "sha256:" + hashlib.sha256(intent).hexdigest(),
        )
        request = self._fixture(
            "settings.request.json",
            self._request_envelope(
                "req-settings",
                {
                    "openAppSettings": {
                        "begin": {
                            "ref": ref,
                            "destination": "SETTINGS_DESTINATION_BATTERY_OPTIMIZATION",
                        }
                    }
                },
            ),
        )
        validate_fixture(request, FINGERPRINT)

        payload = json.loads(request.read_text(encoding="utf-8"))
        payload["execute"]["openAppSettings"]["begin"]["ref"]["logicalId"] = (
            "a1:207:1000:2000:" + "1" * 32
        )
        request.write_text(json.dumps(payload), encoding="utf-8")
        with self.assertRaisesRegex(BridgeContractVerificationError, "logicalId"):
            validate_fixture(request, FINGERPRINT)

        payload["execute"]["openAppSettings"]["begin"]["ref"] = dict(ref)
        payload["execute"]["openAppSettings"]["begin"]["ref"]["logicalId"] = (
            "a1:208:1000:2000:" + "0" * 32
        )
        request.write_text(json.dumps(payload), encoding="utf-8")
        with self.assertRaisesRegex(BridgeContractVerificationError, "logicalId"):
            validate_fixture(request, FINGERPRINT)

        payload["execute"]["openAppSettings"]["begin"]["ref"] = dict(ref)
        payload["execute"]["openAppSettings"]["begin"]["ref"]["expiresUnixMs"] = "200000"
        payload["execute"]["openAppSettings"]["begin"]["ref"]["logicalId"] = (
            "a1:208:1000:200000:" + "1" * 32
        )
        request.write_text(json.dumps(payload), encoding="utf-8")
        with self.assertRaisesRegex(BridgeContractVerificationError, "lifetime"):
            validate_fixture(request, FINGERPRINT)

        payload["execute"]["openAppSettings"]["begin"]["ref"] = ref
        payload["execute"]["openAppSettings"]["begin"]["destination"] = (
            "SETTINGS_DESTINATION_APPLICATION_DETAILS"
        )
        request.write_text(json.dumps(payload), encoding="utf-8")
        with self.assertRaisesRegex(BridgeContractVerificationError, "canonical intent"):
            validate_fixture(request, FINGERPRINT)

    def test_activity_terminal_state_must_match_typed_picker_outcome(self) -> None:
        ref = self._activity_ref(
            211,
            "OPERATION_PICK_PROFILE_FILE",
            "sha256:" + hashlib.sha256(b"{}").hexdigest(),
        )
        request = self._fixture(
            "picker.request.json",
            self._request_envelope(
                "req-picker", {"pickProfileFile": {"query": {"ref": ref}}}
            ),
        )
        descriptor = self._profile_content_descriptor()
        lease = self._profile_content_lease(descriptor)
        response_body = {
            "receipt": {
                "ref": ref,
                "state": "ACTIVITY_REQUEST_STATE_COMPLETED",
                "replayed": False,
                "updatedUnixMs": "1500",
                "terminalUnixMs": "1500",
            },
            "cancelled": {"reason": "user_cancelled"},
        }
        response = self._fixture(
            "picker.response.json",
            self._response_envelope("req-picker", {"pickProfileFile": response_body}),
        )
        with self.assertRaisesRegex(BridgeContractVerificationError, "outcome does not match"):
            validate_fixture_pair_semantics((request, response))
        response_body.pop("cancelled")
        response_body["completed"] = {
            "sourceName": "profile.yaml",
            "contentLease": lease,
        }
        response.write_text(
            json.dumps(self._response_envelope("req-picker", {"pickProfileFile": response_body})),
            encoding="utf-8",
        )
        validate_fixture_pair_semantics((request, response))
        response_body["completed"]["content"] = "rules: []\n"
        response.write_text(
            json.dumps(self._response_envelope("req-picker", {"pickProfileFile": response_body})),
            encoding="utf-8",
        )
        with self.assertRaisesRegex(BridgeContractVerificationError, "only"):
            validate_fixture_pair_semantics((request, response))

        response_body["completed"].pop("content")
        response_body["completed"]["sourceName"] = "../profile.yaml"
        response.write_text(
            json.dumps(self._response_envelope("req-picker", {"pickProfileFile": response_body})),
            encoding="utf-8",
        )
        with self.assertRaisesRegex(BridgeContractVerificationError, "sourceName is unsafe"):
            validate_fixture_pair_semantics((request, response))

        response_body["completed"]["sourceName"] = "profile\u0000.yaml"
        response.write_text(
            json.dumps(self._response_envelope("req-picker", {"pickProfileFile": response_body})),
            encoding="utf-8",
        )
        with self.assertRaisesRegex(BridgeContractVerificationError, "sourceName is unsafe"):
            validate_fixture_pair_semantics((request, response))

        response_body["completed"]["sourceName"] = "profile.yaml"
        response_body["completed"]["contentLease"] = dict(lease)
        response_body["completed"]["contentLease"]["descriptor"] = dict(descriptor)
        response_body["completed"]["contentLease"]["descriptor"]["contentSizeBytes"] = "0"
        response.write_text(
            json.dumps(self._response_envelope("req-picker", {"pickProfileFile": response_body})),
            encoding="utf-8",
        )
        with self.assertRaisesRegex(BridgeContractVerificationError, "positive"):
            validate_fixture_pair_semantics((request, response))

    def test_activity_receipt_enforces_expiry_priority_boundaries(self) -> None:
        ref = self._activity_ref(
            207,
            "OPERATION_ENSURE_NOTIFICATION_PERMISSION",
            "sha256:" + hashlib.sha256(b"{}").hexdigest(),
        )
        request = self._fixture(
            "permission.request.json",
            self._request_envelope(
                "req-permission-expiry",
                {"ensureNotificationPermission": {"query": {"ref": ref}}},
            ),
        )

        def write_response(body: dict[str, object]) -> Path:
            response = self._fixture(
                "permission.response.json",
                self._response_envelope(
                    "req-permission-expiry",
                    {"ensureNotificationPermission": body},
                ),
            )
            return response

        pending = {
            "receipt": {
                "ref": ref,
                "state": "ACTIVITY_REQUEST_STATE_PENDING",
                "replayed": False,
                "updatedUnixMs": "2000",
            }
        }
        with self.assertRaisesRegex(BridgeContractVerificationError, "reached its expiry"):
            validate_fixture_pair_semantics((request, write_response(pending)))

        completed = {
            "receipt": {
                "ref": ref,
                "state": "ACTIVITY_REQUEST_STATE_COMPLETED",
                "replayed": False,
                "updatedUnixMs": "2000",
                "terminalUnixMs": "2000",
            },
            "completed": {
                "granted": True,
                "required": True,
                "requested": True,
                "permanentlyDenied": False,
            },
        }
        with self.assertRaisesRegex(BridgeContractVerificationError, "expiry-priority"):
            validate_fixture_pair_semantics((request, write_response(completed)))

        expired = {
            "receipt": {
                "ref": ref,
                "state": "ACTIVITY_REQUEST_STATE_EXPIRED",
                "replayed": False,
                "updatedUnixMs": "2000",
                "terminalUnixMs": "2000",
            },
            "expired": {"expiredUnixMs": "2000"},
        }
        validate_fixture_pair_semantics((request, write_response(expired)))
        expired["expired"] = {"expiredUnixMs": "2001"}
        with self.assertRaisesRegex(BridgeContractVerificationError, "differs from its ref"):
            validate_fixture_pair_semantics((request, write_response(expired)))

    def test_diagnostics_export_rejects_chunk_hash_mismatch(self) -> None:
        content = b"diagnostics\n"
        content_hash = "sha256:" + hashlib.sha256(content).hexdigest()
        manifest = {
            "fileName": "netpilot-diagnostics.txt",
            "mediaType": "text/plain; charset=utf-8",
            "contentSizeBytes": str(len(content)),
            "contentSha256": content_hash,
            "chunkCount": 1,
        }
        canonical_manifest = json.dumps(
            {
                "chunk_count": 1,
                "content_sha256": content_hash,
                "content_size_bytes": len(content),
                "file_name": "netpilot-diagnostics.txt",
                "media_type": "text/plain; charset=utf-8",
            },
            separators=(",", ":"),
            sort_keys=True,
        ).encode("utf-8")
        ref = self._activity_ref(
            210,
            "OPERATION_EXPORT_DIAGNOSTICS",
            "sha256:" + hashlib.sha256(canonical_manifest).hexdigest(),
        )
        body = {
            "ref": ref,
            "manifest": manifest,
            "firstChunk": {
                "index": 0,
                "data": "ZGlhZ25vc3RpY3MK",
                "dataSha256": FINGERPRINT,
            },
        }
        request = self._fixture(
            "export.request.json",
            self._request_envelope(
                "req-export", {"exportDiagnostics": {"begin": body}}
            ),
        )
        with self.assertRaisesRegex(BridgeContractVerificationError, "does not match data"):
            validate_fixture(request, FINGERPRINT)
        body["firstChunk"]["dataSha256"] = content_hash
        request.write_text(
            json.dumps(
                self._request_envelope(
                    "req-export", {"exportDiagnostics": {"begin": body}}
                )
            ),
            encoding="utf-8",
        )
        validate_fixture(request, FINGERPRINT)

    def test_diagnostics_export_fixture_family_binds_aggregate_and_progress(self) -> None:
        fixtures = self._canonical_diagnostics_fixture_family()

        validate_diagnostics_export_fixture_family(fixtures)

        append = next(path for path in fixtures if path.name == "append.request.json")
        payload = json.loads(append.read_text(encoding="utf-8"))
        payload["execute"]["exportDiagnostics"]["appendChunk"]["chunk"]["index"] = 2
        append.write_text(json.dumps(payload), encoding="utf-8")
        with self.assertRaisesRegex(
            BridgeContractVerificationError, "exceeds manifest chunkCount"
        ):
            validate_diagnostics_export_fixture_family(fixtures)

    def test_diagnostics_export_completed_uses_provider_actual_safe_name(self) -> None:
        fixtures = self._canonical_diagnostics_fixture_family()
        query = next(path for path in fixtures if path.name == "query.response.json")
        payload = json.loads(query.read_text(encoding="utf-8"))
        export = payload["execute"]["exportDiagnostics"]

        self.assertEqual(
            "netpilot-diagnostics.txt",
            export["progress"]["manifest"]["fileName"],
        )
        self.assertEqual(
            "netpilot-diagnostics.plain",
            export["completed"]["fileName"],
        )
        validate_diagnostics_export_fixture_family(fixtures)

        export["completed"]["fileName"] = "NetPilot 诊断报告.log"
        query.write_text(json.dumps(payload), encoding="utf-8")
        validate_diagnostics_export_fixture_family(fixtures)

        export["completed"]["fileName"] = "n" * 249 + ".plain"
        query.write_text(json.dumps(payload), encoding="utf-8")
        validate_diagnostics_export_fixture_family(fixtures)

    def test_diagnostics_export_rejects_unsafe_requested_and_actual_names(self) -> None:
        unsafe_names = (
            "",
            " ",
            " netpilot-diagnostics.txt",
            "netpilot-diagnostics.txt ",
            ".",
            "..",
            "folder/netpilot-diagnostics.txt",
            "folder\\netpilot-diagnostics.txt",
            "netpilot:diagnostics.txt",
            "netpilot*diagnostics.txt",
            "netpilot?diagnostics.txt",
            'netpilot"diagnostics.txt',
            "netpilot<diagnostics.txt",
            "netpilot>diagnostics.txt",
            "netpilot|diagnostics.txt",
            "netpilot\u0000diagnostics.txt",
            "netpilot\u001fdiagnostics.txt",
            "netpilot\u007fdiagnostics.txt",
            "netpilot\u0085diagnostics.txt",
            "n" * 256,
            "\ud800.txt",
        )

        for unsafe_name in unsafe_names:
            with self.subTest(kind="requested", file_name=repr(unsafe_name)):
                fixtures = self._canonical_diagnostics_fixture_family()
                begin = next(
                    path for path in fixtures if path.name == "begin.request.json"
                )
                payload = json.loads(begin.read_text(encoding="utf-8"))
                payload["execute"]["exportDiagnostics"]["begin"]["manifest"][
                    "fileName"
                ] = unsafe_name
                begin.write_text(json.dumps(payload), encoding="utf-8")
                with self.assertRaisesRegex(
                    BridgeContractVerificationError,
                    "(?:must be non-empty|not a safe document basename)",
                ):
                    validate_diagnostics_export_fixture_family(fixtures)

            with self.subTest(kind="actual", file_name=repr(unsafe_name)):
                fixtures = self._canonical_diagnostics_fixture_family()
                query = next(
                    path for path in fixtures if path.name == "query.response.json"
                )
                payload = json.loads(query.read_text(encoding="utf-8"))
                payload["execute"]["exportDiagnostics"]["completed"][
                    "fileName"
                ] = unsafe_name
                query.write_text(json.dumps(payload), encoding="utf-8")
                with self.assertRaisesRegex(
                    BridgeContractVerificationError,
                    "(?:must be non-empty|not a safe document basename)",
                ):
                    validate_diagnostics_export_fixture_family(fixtures)

    def test_diagnostics_export_completed_content_still_matches_manifest(self) -> None:
        for field, replacement in (
            ("contentSha256", "sha256:" + "f" * 64),
            ("bytesWritten", "20"),
        ):
            with self.subTest(field=field):
                fixtures = self._canonical_diagnostics_fixture_family()
                query = next(
                    path for path in fixtures if path.name == "query.response.json"
                )
                payload = json.loads(query.read_text(encoding="utf-8"))
                payload["execute"]["exportDiagnostics"]["completed"][
                    field
                ] = replacement
                query.write_text(json.dumps(payload), encoding="utf-8")
                with self.assertRaisesRegex(
                    BridgeContractVerificationError,
                    "completed content does not match manifest",
                ):
                    validate_diagnostics_export_fixture_family(fixtures)

        fixtures = self._canonical_diagnostics_fixture_family()
        query = next(path for path in fixtures if path.name == "query.response.json")
        payload = json.loads(query.read_text(encoding="utf-8"))
        payload["execute"]["exportDiagnostics"]["completed"]["destinationUri"] = ""
        query.write_text(json.dumps(payload), encoding="utf-8")
        with self.assertRaisesRegex(
            BridgeContractVerificationError,
            "completed.destinationUri must be non-empty",
        ):
            validate_diagnostics_export_fixture_family(fixtures)

    def test_diagnostics_export_fixture_family_rejects_aggregate_mismatch(self) -> None:
        fixtures = self._canonical_diagnostics_fixture_family()
        append = next(path for path in fixtures if path.name == "append.request.json")
        payload = json.loads(append.read_text(encoding="utf-8"))
        chunk = payload["execute"]["exportDiagnostics"]["appendChunk"]["chunk"]
        chunk["data"] = "eA=="
        chunk["dataSha256"] = "sha256:" + hashlib.sha256(b"x").hexdigest()
        append.write_text(json.dumps(payload), encoding="utf-8")

        with self.assertRaisesRegex(
            BridgeContractVerificationError, "aggregate size"
        ):
            validate_diagnostics_export_fixture_family(fixtures)

    def test_diagnostics_export_fixture_family_rejects_manifest_rewrite(self) -> None:
        fixtures = self._canonical_diagnostics_fixture_family()
        append = next(path for path in fixtures if path.name == "append.response.json")
        payload = json.loads(append.read_text(encoding="utf-8"))
        payload["execute"]["exportDiagnostics"]["progress"]["manifest"][
            "fileName"
        ] = "rewritten.txt"
        append.write_text(json.dumps(payload), encoding="utf-8")

        with self.assertRaisesRegex(
            BridgeContractVerificationError, "rewrote the immutable manifest"
        ):
            validate_diagnostics_export_fixture_family(fixtures)

    def test_diagnostics_export_fixture_family_rejects_progress_regression(self) -> None:
        fixtures = self._canonical_diagnostics_fixture_family()
        append = next(path for path in fixtures if path.name == "append.response.json")
        payload = json.loads(append.read_text(encoding="utf-8"))
        progress = payload["execute"]["exportDiagnostics"]["progress"]
        progress["chunksReceived"] = 0
        progress["bytesReceived"] = "0"
        append.write_text(json.dumps(payload), encoding="utf-8")

        with self.assertRaisesRegex(BridgeContractVerificationError, "not monotonic"):
            validate_diagnostics_export_fixture_family(fixtures)

    def test_prepare_tunnel_artifact_deadline_is_non_negative(self) -> None:
        host_execution = self._host_execution_capability()
        request = self._fixture(
            "prepare.request.json",
            self._request_envelope(
                "req-prepare",
                {
                    "prepareTunnelArtifact": {
                        "profileId": "profile-1",
                        "minimumStateVersion": self._state_version(2),
                        "target": "TUNNEL_ARTIFACT_TARGET_MIHOMO",
                        "hostExecutionCapability": host_execution,
                    }
                },
            ),
        )
        body = {
            "profileId": "profile-1",
            "sourceStateVersion": self._state_version(2),
            "target": "TUNNEL_ARTIFACT_TARGET_MIHOMO",
            "configYaml": "{}",
            "configHash": "1" * 64,
            "validUntilUnixSeconds": "3600",
            "hostExecutionCapability": host_execution,
        }

        def response() -> Path:
            return self._fixture(
                "prepare.response.json",
                self._response_envelope(
                    "req-prepare", {"prepareTunnelArtifact": body}
                ),
            )

        validate_fixture_pair_semantics((request, response()))
        body["validUntilUnixSeconds"] = "0"
        validate_fixture_pair_semantics((request, response()))
        body["validUntilUnixSeconds"] = "-1"
        with self.assertRaisesRegex(BridgeContractVerificationError, "non-negative"):
            validate_fixture_pair_semantics((request, response()))

    def test_prepare_tunnel_artifact_requires_exact_host_execution_capability(self) -> None:
        host_execution = self._host_execution_capability()
        request_body = {
            "profileId": "profile-1",
            "minimumStateVersion": self._state_version(2),
            "target": "TUNNEL_ARTIFACT_TARGET_MIHOMO",
            "hostExecutionCapability": host_execution,
        }
        response_body = {
            "profileId": "profile-1",
            "sourceStateVersion": self._state_version(2),
            "target": "TUNNEL_ARTIFACT_TARGET_MIHOMO",
            "configYaml": "{}",
            "configHash": "1" * 64,
            "hostExecutionCapability": host_execution,
        }

        def fixtures() -> tuple[Path, Path]:
            return (
                self._fixture(
                    "prepare.request.json",
                    self._request_envelope(
                        "req-prepare-capability",
                        {"prepareTunnelArtifact": request_body},
                    ),
                ),
                self._fixture(
                    "prepare.response.json",
                    self._response_envelope(
                        "req-prepare-capability",
                        {"prepareTunnelArtifact": response_body},
                    ),
                ),
            )

        validate_fixture_pair_semantics(fixtures())

        request_body.pop("hostExecutionCapability")
        with self.assertRaisesRegex(BridgeContractVerificationError, "host execution capability"):
            validate_fixture_pair_semantics(fixtures())
        request_body["hostExecutionCapability"] = host_execution

        response_body["hostExecutionCapability"] = {
            **host_execution,
            "revision": 3,
        }
        with self.assertRaisesRegex(BridgeContractVerificationError, "host execution capability"):
            validate_fixture_pair_semantics(fixtures())

        response_body["hostExecutionCapability"] = host_execution
        for field, invalid in (
            ("platform", "PLATFORM_UNSPECIFIED"),
            ("ingressMode", "TUNNEL_ARTIFACT_INGRESS_MODE_UNSPECIFIED"),
            ("ruleSetPolicy", "TUNNEL_ARTIFACT_RULE_SET_POLICY_UNSPECIFIED"),
            (
                "ownerRuleResolution",
                "TUNNEL_ARTIFACT_OWNER_RULE_RESOLUTION_UNSPECIFIED",
            ),
        ):
            candidate = self._host_execution_capability()
            candidate[field] = invalid
            request_body["hostExecutionCapability"] = candidate
            response_body["hostExecutionCapability"] = candidate
            with self.subTest(field=field), self.assertRaisesRegex(
                BridgeContractVerificationError,
                "host execution capability",
            ):
                validate_fixture_pair_semantics(fixtures())

        candidate = self._host_execution_capability()
        tun = candidate["tun"]
        self.assertIsInstance(tun, dict)
        tun["stack"] = "lwip"
        request_body["hostExecutionCapability"] = candidate
        response_body["hostExecutionCapability"] = candidate
        with self.assertRaisesRegex(
            BridgeContractVerificationError,
            "TUN stack is unsupported",
        ):
            validate_fixture_pair_semantics(fixtures())

    def test_reconcile_expired_decision_caches_fixture_is_strict(self) -> None:
        request_body = {"profileId": "profile-1"}
        request = self._fixture(
            "expiry.request.json",
            self._request_envelope(
                "req-expiry", {"reconcileExpiredDecisionCaches": request_body}
            ),
        )
        body = {
            "profileId": "profile-1",
            "changed": True,
            "expiredDecisionCount": 2,
            "stateVersion": self._state_version(3),
            "committedUnixSeconds": "1700000000",
            "nextDecisionExpiryUnixSeconds": "1700000060",
        }

        def response() -> Path:
            return self._fixture(
                "expiry.response.json",
                self._response_envelope(
                    "req-expiry", {"reconcileExpiredDecisionCaches": body}
                ),
            )

        validate_fixture_pair_semantics((request, response()))
        body.clear()
        body.update(
            {
                "profileId": "profile-1",
                "changed": False,
                "expiredDecisionCount": 0,
                "stateVersion": self._state_version(3),
            }
        )
        validate_fixture_pair_semantics((request, response()))

        body["expiredDecisionCount"] = 1
        with self.assertRaisesRegex(BridgeContractVerificationError, "changed/count"):
            validate_fixture_pair_semantics((request, response()))
        body["changed"] = True
        with self.assertRaisesRegex(BridgeContractVerificationError, "commit presence"):
            validate_fixture_pair_semantics((request, response()))
        body["committedUnixSeconds"] = "1700000000"
        body["nextDecisionExpiryUnixSeconds"] = "1700000000"
        with self.assertRaisesRegex(BridgeContractVerificationError, "next deadline"):
            validate_fixture_pair_semantics((request, response()))

        request_with_ref = self._request_envelope(
            "req-expiry-ref",
            {"reconcileExpiredDecisionCaches": request_body},
            mutation_ref=self._mutation_ref("OPERATION_SAVE_PROFILE"),
        )
        request_path = self._fixture("expiry-ref.request.json", request_with_ref)
        with self.assertRaisesRegex(BridgeContractVerificationError, "non-mutation"):
            validate_fixture(request_path, FINGERPRINT)

    def test_runtime_evidence_requests_require_stable_unique_item_identity(self) -> None:
        provenance = self._runtime_evidence_provenance()
        cases = {
            "reportMetricSamples": (
                "samples",
                {
                    "id": "metric-1",
                    "profileId": "profile-1",
                    "matchKind": "DOMAIN",
                    "matchValue": "example.com",
                    "path": {"type": "PATH_TYPE_DIRECT"},
                    "success": True,
                    "recordedUnixSeconds": "1000",
                },
            ),
            "reportRuntimeObservations": (
                "observations",
                {
                    "id": "observation-1",
                    "profileId": "profile-1",
                    "state": "connected",
                    "host": "example.com",
                    "createdUnixSeconds": "999",
                    "observedUnixSeconds": "1000",
                },
            ),
        }
        for operation, (items_field, item) in cases.items():
            with self.subTest(operation=operation):
                body = {
                    "profileId": "profile-1",
                    "evidenceBatchId": "batch-1",
                    items_field: [item, {**item, "id": "item-2"}],
                    "observationLimit": 10,
                    "metricSampleLimit": 10,
                    "provenance": provenance,
                }
                path = self._fixture(
                    f"{operation}.request.json",
                    self._request_envelope("req-" + operation, {operation: body}),
                )
                validate_fixture(path, FINGERPRINT)
                body[items_field][1]["id"] = item["id"]
                path.write_text(
                    json.dumps(self._request_envelope("req-" + operation, {operation: body})),
                    encoding="utf-8",
                )
                with self.assertRaisesRegex(BridgeContractVerificationError, "repeats evidence item ID"):
                    validate_fixture(path, FINGERPRINT)
                body[items_field][1]["id"] = "item-2"
                body[items_field][1]["profileId"] = "profile-2"
                path.write_text(
                    json.dumps(self._request_envelope("req-" + operation, {operation: body})),
                    encoding="utf-8",
                )
                with self.assertRaisesRegex(BridgeContractVerificationError, "does not match its batch"):
                    validate_fixture(path, FINGERPRINT)

    def test_runtime_evidence_pairs_bind_batch_counts_profile_and_state_version(self) -> None:
        provenance = self._runtime_evidence_provenance()
        runtime = {
            "profileId": "profile-1",
            "runtimePolicy": {"profileId": "profile-1"},
            "stateVersion": self._state_version(2),
        }
        cases = {
            "reportMetricSamples": (
                "samples",
                {
                    "id": "metric-1",
                    "profileId": "profile-1",
                    "matchKind": "DOMAIN",
                    "matchValue": "example.com",
                    "path": {"type": "PATH_TYPE_DIRECT"},
                    "success": True,
                    "recordedUnixSeconds": "1000",
                },
                {
                    "evidenceBatchId": "batch-1",
                    "runtimeConfig": runtime,
                    "executableRouteChanged": False,
                    "committedStateVersion": self._state_version(2),
                    "acceptedCount": 1,
                    "provenance": provenance,
                },
            ),
            "reportRuntimeObservations": (
                "observations",
                {
                    "id": "observation-1",
                    "profileId": "profile-1",
                    "state": "connected",
                    "host": "example.com",
                    "createdUnixSeconds": "999",
                    "observedUnixSeconds": "1000",
                },
                {
                    "evidenceBatchId": "batch-1",
                    "runtimeConfig": runtime,
                    "acceptedCount": 1,
                    "provenance": provenance,
                },
            ),
        }
        for operation, (items_field, item, response_body) in cases.items():
            with self.subTest(operation=operation):
                request_body = {
                    "profileId": "profile-1",
                    "evidenceBatchId": "batch-1",
                    items_field: [item],
                    "observationLimit": 10,
                    "metricSampleLimit": 10,
                    "provenance": provenance,
                }
                request = self._fixture(
                    f"{operation}.request.json",
                    self._request_envelope("req-" + operation, {operation: request_body}),
                )

                def response() -> Path:
                    return self._fixture(
                        f"{operation}.response.json",
                        self._response_envelope("req-" + operation, {operation: response_body}),
                    )

                validate_fixture_pair_semantics((request, response()))
                response_body["evidenceBatchId"] = "batch-2"
                with self.assertRaisesRegex(BridgeContractVerificationError, "changed evidenceBatchId"):
                    validate_fixture_pair_semantics((request, response()))
                response_body["evidenceBatchId"] = "batch-1"
                response_body["acceptedCount"] = 0
                with self.assertRaisesRegex(BridgeContractVerificationError, "count sum"):
                    validate_fixture_pair_semantics((request, response()))
                response_body["acceptedCount"] = 1
                response_body["runtimeConfig"] = {**runtime, "profileId": "profile-2"}
                with self.assertRaisesRegex(BridgeContractVerificationError, "runtimeConfig profile"):
                    validate_fixture_pair_semantics((request, response()))
                response_body["runtimeConfig"] = runtime

        metric_response = cases["reportMetricSamples"][2]
        metric_response["committedStateVersion"] = self._state_version(3)
        metric_request = self._fixture(
            "metric-state.request.json",
            self._request_envelope(
                "req-metric-state",
                {
                    "reportMetricSamples": {
                        "profileId": "profile-1",
                        "evidenceBatchId": "batch-state",
                        "samples": [cases["reportMetricSamples"][1]],
                        "observationLimit": 10,
                        "metricSampleLimit": 10,
                        "provenance": provenance,
                    }
                },
            ),
        )
        metric_response_path = self._fixture(
            "metric-state.response.json",
            self._response_envelope(
                "req-metric-state",
                {"reportMetricSamples": {**metric_response, "evidenceBatchId": "batch-state"}},
            ),
        )
        with self.assertRaisesRegex(BridgeContractVerificationError, "StateVersion values disagree"):
            validate_fixture_pair_semantics((metric_request, metric_response_path))

    def test_runtime_path_plan_pair_echoes_context_and_proves_route_plan(self) -> None:
        request_body = {
            "context": {
                "profileId": "profile-1",
                "expectedStateVersion": self._state_version(2),
                "networkContext": {
                    "androidNetworkGeneration": "1",
                    "revision": "1",
                    "transport": "RUNTIME_NETWORK_TRANSPORT_WIFI",
                    "metered": False,
                    "ipv4Available": True,
                    "ipv6Available": False,
                    "dnsEpoch": "1",
                    "routeEpoch": "1",
                },
            },
            "host": "example.com",
        }
        body = {
            "profileId": "profile-1",
            "sourceStateVersion": self._state_version(2),
            "paths": [{"type": "PATH_TYPE_DIRECT"}],
            "primary": {"type": "PATH_TYPE_DIRECT"},
            "hedgeDelayMs": 0,
            "confidenceBps": 0,
            "reasonCode": "ROUTE_PLAN_REASON_CODE_FIXED_PATH",
            "validUntilUnixMs": "1735689900000",
            "routePlanGeneration": "2",
            "graphGeneration": "2",
            "graphSha256": "sha256:" + "2" * 64,
            "policySha256": "sha256:" + "3" * 64,
            "eligibleCandidateCount": 1,
            "networkContextId": "unobserved:" + "1" * 32,
            "source": "RUNTIME_PATH_PLAN_SOURCE_RUNTIME_POLICY",
            "matchKey": {"kind": "RUNTIME_MATCH_KIND_DOMAIN", "value": "example.com"},
            "probePolicy": {
                "enabled": True,
                "logLevel": "RUNTIME_LOG_LEVEL_INFO",
                "suspectThreshold": 2,
                "probeTimeoutMs": 5000,
                "probeExpected": "auto",
            },
        }
        request = self._fixture(
            "plan.request.json",
            self._request_envelope("req-plan", {"planRuntimePaths": request_body}),
        )

        def response() -> Path:
            return self._fixture(
                "plan.response.json",
                self._response_envelope("req-plan", {"planRuntimePaths": body}),
            )

        validate_fixture_pair_semantics((request, response()))
        body["profileId"] = "profile-2"
        with self.assertRaisesRegex(BridgeContractVerificationError, "profileId does not echo"):
            validate_fixture_pair_semantics((request, response()))
        body["profileId"] = "profile-1"
        body["sourceStateVersion"] = self._state_version(3)
        with self.assertRaisesRegex(BridgeContractVerificationError, "StateVersion does not echo"):
            validate_fixture_pair_semantics((request, response()))
        body["sourceStateVersion"] = self._state_version(2)
        body["source"] = "RUNTIME_PATH_PLAN_SOURCE_UNSPECIFIED"
        with self.assertRaisesRegex(BridgeContractVerificationError, "source is unspecified"):
            validate_fixture_pair_semantics((request, response()))
        body["source"] = "RUNTIME_PATH_PLAN_SOURCE_RUNTIME_POLICY"
        body["probePolicy"]["probeTimeoutMs"] = 60000
        with self.assertRaisesRegex(BridgeContractVerificationError, "probePolicy bounds"):
            validate_fixture_pair_semantics((request, response()))

    def test_runtime_observation_fixture_family_freezes_exact_owner_and_metadata(
        self,
    ) -> None:
        with tempfile.TemporaryDirectory() as directory:
            source = (
                Path(__file__).resolve().parents[2]
                / "contracts/netpilot/v1/testdata/list_runtime_observations"
            )
            fixtures = []
            for source_path in sorted(source.glob("*.json")):
                destination = Path(directory) / source_path.name
                destination.write_bytes(source_path.read_bytes())
                fixtures.append(destination)

            validate_fixture_pair_semantics(fixtures)
            validate_runtime_observation_fixture_family(fixtures)

            continuation = next(
                path for path in fixtures if path.name == "continuation.response.json"
            )
            payload = json.loads(continuation.read_text(encoding="utf-8"))
            payload["execute"]["listRuntimeObservations"]["snapshotId"] = (
                "ros1_" + "C" * 32
            )
            continuation.write_text(json.dumps(payload), encoding="utf-8")
            with self.assertRaisesRegex(
                BridgeContractVerificationError,
                "changed frozen snapshotId",
            ):
                validate_runtime_observation_fixture_family(fixtures)

            payload["execute"]["listRuntimeObservations"]["snapshotId"] = (
                "ros1_" + "B" * 32
            )
            payload["execute"]["listRuntimeObservations"]["observations"][0][
                "provenance"
            ]["tunnelSession"]["revision"] = "10"
            continuation.write_text(json.dumps(payload), encoding="utf-8")
            with self.assertRaisesRegex(
                BridgeContractVerificationError,
                "exact page owner",
            ):
                validate_fixture_pair_semantics(fixtures)

    def test_runtime_metric_and_change_fixture_families_freeze_page_metadata(
        self,
    ) -> None:
        cases = (
            (
                "list_runtime_metric_samples",
                "listRuntimeMetricSamples",
                validate_runtime_metric_sample_fixture_family,
                "rms1_" + "C" * 32,
            ),
            (
                "list_runtime_changes",
                "listRuntimeChanges",
                validate_runtime_change_fixture_family,
                "rcs1_" + "C" * 32,
            ),
        )
        for directory_name, operation, validator, changed_snapshot in cases:
            with self.subTest(operation=operation), tempfile.TemporaryDirectory() as directory:
                source = (
                    Path(__file__).resolve().parents[2]
                    / "contracts/netpilot/v1/testdata"
                    / directory_name
                )
                fixtures = []
                for source_path in sorted(source.glob("*.json")):
                    destination = Path(directory) / source_path.name
                    destination.write_bytes(source_path.read_bytes())
                    fixtures.append(destination)

                validate_fixture_pair_semantics(fixtures)
                validator(fixtures)

                continuation = next(
                    path
                    for path in fixtures
                    if path.name == "continuation.response.json"
                )
                payload = json.loads(continuation.read_text(encoding="utf-8"))
                payload["execute"][operation]["snapshotId"] = changed_snapshot
                continuation.write_text(json.dumps(payload), encoding="utf-8")
                with self.assertRaisesRegex(
                    BridgeContractVerificationError,
                    "changed frozen snapshotId",
                ):
                    validator(fixtures)

    def test_runtime_change_rollback_projection_fails_closed(self) -> None:
        profile_id = "profile-1"
        provenance = self._runtime_evidence_provenance()
        change = {
            "id": "change-1",
            "profileId": profile_id,
            "kind": "runtime_policy",
            "action": "update",
            "previousRuntimePolicy": {
                "profileId": profile_id,
                "enabled": True,
                "candidatePaths": [{"type": "PATH_TYPE_DIRECT"}],
                "strategy": "RUNTIME_STRATEGY_BALANCED",
            },
            "previousRuleOverlay": {
                "id": "rule-1",
                "profileId": profile_id,
                "enabled": True,
                "kind": "DOMAIN",
                "value": "example.com",
                "strategy": "RUNTIME_STRATEGY_MANUAL_ORDER",
            },
            "previousDecisionCache": {
                "id": "cache-1",
                "profileId": profile_id,
                "matchKind": "DOMAIN",
                "matchValue": "example.com",
                "selectedPath": {"type": "PATH_TYPE_DIRECT"},
                "strategy": "RUNTIME_STRATEGY_BALANCED",
            },
            "previousMetricSamples": [
                {
                    "id": "metric-1",
                    "profileId": profile_id,
                    "matchKind": "DOMAIN",
                    "matchValue": "example.com",
                    "path": {"type": "PATH_TYPE_DIRECT"},
                    "success": True,
                    "recordedUnixSeconds": "1000",
                    "provenance": provenance,
                }
            ],
            "createdUnixSeconds": "1000",
        }
        request = self._fixture(
            "runtime-change-rollback.request.json",
            self._request_envelope(
                "req-runtime-change-rollback",
                {
                    "listRuntimeChanges": {
                        "start": {
                            "profileId": profile_id,
                            "pageSize": 1,
                            "minimumStateVersion": self._state_version(2),
                        }
                    }
                },
            ),
        )

        def response(body: dict[str, object]) -> Path:
            return self._fixture(
                "runtime-change-rollback.response.json",
                self._response_envelope(
                    "req-runtime-change-rollback",
                    {
                        "listRuntimeChanges": {
                            "profileId": profile_id,
                            "changes": [body],
                            "sourceTotal": 1,
                            "stateVersion": self._state_version(2),
                            "snapshotId": "rcs1_" + "A" * 32,
                            "snapshotUnixMs": "1500",
                            "sourceRetentionSaturated": False,
                        }
                    },
                ),
            )

        validate_fixture_pair_semantics((request, response(change)))

        invalid_cases = (
            (
                "change id",
                lambda body: body.__setitem__("id", "bad change id"),
                r"\.id is invalid",
            ),
            (
                "runtime policy profile",
                lambda body: body["previousRuntimePolicy"].__setitem__(
                    "profileId",
                    "profile-other",
                ),
                "another profile",
            ),
            (
                "rule overlay profile",
                lambda body: body["previousRuleOverlay"].__setitem__(
                    "profileId",
                    "profile-other",
                ),
                "another profile",
            ),
            (
                "decision cache profile",
                lambda body: body["previousDecisionCache"].__setitem__(
                    "profileId",
                    "profile-other",
                ),
                "another profile",
            ),
            (
                "metric sample profile",
                lambda body: body["previousMetricSamples"][0].__setitem__(
                    "profileId",
                    "profile-other",
                ),
                "page owner",
            ),
            (
                "metric sample provenance",
                lambda body: body["previousMetricSamples"][0]["provenance"][
                    "producer"
                ].__setitem__(
                    "kind",
                    "RUNTIME_EVIDENCE_PRODUCER_KIND_STARTUP_SELF_TEST",
                ),
                "invalid for this operation",
            ),
        )
        for name, mutate, expected in invalid_cases:
            with self.subTest(case=name):
                body = json.loads(json.dumps(change))
                mutate(body)
                with self.assertRaisesRegex(
                    BridgeContractVerificationError,
                    expected,
                ):
                    validate_fixture_pair_semantics((request, response(body)))

    def test_core_lifecycle_pairs_fix_data_dir_state_and_correlation(self) -> None:
        cases = (
            (
                "initializeCore",
                {"dataDir": "/data/user/0/app.netpilot.android/no_backup/netpilot"},
                "CORE_LIFECYCLE_STATE_INITIALIZED",
            ),
            ("flushCore", {}, "CORE_LIFECYCLE_STATE_FLUSHED"),
            ("closeCore", {}, "CORE_LIFECYCLE_STATE_CLOSED"),
        )
        for operation, request_body, expected_state in cases:
            with self.subTest(operation=operation):
                request = self._fixture(
                    f"{operation}.request.json",
                    self._request_envelope(f"req-{operation}", {operation: request_body}),
                )

                def response(
                    *, state: str = expected_state, request_id: str = f"req-{operation}"
                ) -> Path:
                    return self._fixture(
                        f"{operation}.response.json",
                        self._response_envelope(
                            request_id,
                            {operation: {"state": state}},
                        ),
                    )

                validate_fixture_pair_semantics((request, response()))
                with self.assertRaisesRegex(BridgeContractVerificationError, "state must be"):
                    validate_fixture_pair_semantics(
                        (request, response(state="CORE_LIFECYCLE_STATE_CLOSED" if operation != "closeCore" else "CORE_LIFECYCLE_STATE_FLUSHED"))
                    )
                with self.assertRaisesRegex(BridgeContractVerificationError, "correlation"):
                    validate_fixture_pair_semantics((request, response(request_id="wrong-id")))

        invalid_initialize = self._fixture(
            "invalid-initialize.request.json",
            self._request_envelope(
                "req-invalid-initialize",
                {"initializeCore": {"dataDir": ""}},
            ),
        )
        initialize_response = self._fixture(
            "invalid-initialize.response.json",
            self._response_envelope(
                "req-invalid-initialize",
                {"initializeCore": {"state": "CORE_LIFECYCLE_STATE_INITIALIZED"}},
            ),
        )
        with self.assertRaisesRegex(BridgeContractVerificationError, "dataDir"):
            validate_fixture_pair_semantics((invalid_initialize, initialize_response))

    def test_redact_text_pair_never_leaks_secret_and_preserves_correlation(self) -> None:
        request = self._fixture(
            "redact.request.json",
            self._request_envelope(
                "req-redact",
                {"redactText": {"text": "password=secret-value"}},
            ),
        )

        def response(text: str, *, request_id: str = "req-redact") -> Path:
            return self._fixture(
                "redact.response.json",
                self._response_envelope(
                    request_id,
                    {"redactText": {"text": text}},
                ),
            )

        validate_fixture_pair_semantics((request, response("password=[REDACTED]")))
        with self.assertRaisesRegex(BridgeContractVerificationError, "leaked"):
            validate_fixture_pair_semantics((request, response("password=secret-value")))
        with self.assertRaisesRegex(BridgeContractVerificationError, "leaked"):
            validate_fixture_pair_semantics((request, response("secret-value")))
        with self.assertRaisesRegex(BridgeContractVerificationError, "correlation"):
            validate_fixture_pair_semantics(
                (request, response("password=[REDACTED]", request_id="wrong-id"))
            )

    def test_profile_content_pair_uses_exact_utf8_bytes_and_full_hash_fence(self) -> None:
        content = "  # 中文原文\r\nrules: []\n\n"
        raw = content.encode("utf-8")
        content_hash = "sha256:" + hashlib.sha256(raw).hexdigest()
        request = self._fixture(
            "content.request.json",
            self._request_envelope(
                "req-content",
                {
                    "getProfileContent": {
                        "profileId": "profile_000102030405060708090a0b0c0d0e0f",
                        "expectedContentSha256": content_hash,
                    }
                },
            ),
        )
        response = self._fixture(
            "content.response.json",
            self._response_envelope(
                "req-content",
                {
                    "getProfileContent": {
                        "profileId": "profile_000102030405060708090a0b0c0d0e0f",
                        "contentSha256": content_hash,
                        "contentSizeBytes": str(len(raw)),
                        "content": content,
                        "stateVersion": self._state_version(7),
                    }
                },
            ),
        )
        validate_fixture(request, FINGERPRINT)
        validate_fixture_pair_semantics((request, response))

        payload = json.loads(response.read_text(encoding="utf-8"))
        payload["execute"]["getProfileContent"]["contentSizeBytes"] = str(len(content))
        response.write_text(json.dumps(payload), encoding="utf-8")
        with self.assertRaisesRegex(BridgeContractVerificationError, "byte size"):
            validate_fixture_pair_semantics((request, response))

        payload["execute"]["getProfileContent"]["contentSizeBytes"] = str(len(raw))
        payload["execute"]["getProfileContent"]["content"] = "\ud800"
        response.write_text(json.dumps(payload), encoding="utf-8")
        with self.assertRaisesRegex(BridgeContractVerificationError, "valid UTF-8"):
            validate_fixture_pair_semantics((request, response))

        request_payload = json.loads(request.read_text(encoding="utf-8"))
        request_payload["execute"]["getProfileContent"]["expectedContentSha256"] = (
            "sha256:" + "A" * 64
        )
        request.write_text(json.dumps(request_payload), encoding="utf-8")
        with self.assertRaisesRegex(BridgeContractVerificationError, "content fence"):
            validate_fixture(request, FINGERPRINT)

    def test_profile_detail_pair_is_full_typed_and_exactly_content_fenced(self) -> None:
        content_hash = "sha256:" + "1" * 64
        request = self._fixture(
            "detail.request.json",
            self._request_envelope(
                "req-detail",
                {
                    "getProfileDetail": {
                        "profileId": "profile_000102030405060708090a0b0c0d0e0f",
                        "expectedContentSha256": content_hash,
                        "minimumStateVersion": self._state_version(7),
                    }
                },
            ),
        )
        response = self._fixture(
            "detail.response.json",
            self._response_envelope(
                "req-detail",
                {
                    "getProfileDetail": {
                        "profile": {
                            "id": "profile_000102030405060708090a0b0c0d0e0f",
                            "sourceName": "profile.yaml",
                            "configHash": "config-1",
                            "engine": "mihomo",
                            "nodes": [
                                {
                                    "displayName": "node-a",
                                    "type": "ss",
                                    "endpointHash": "endpoint-1",
                                }
                            ],
                            "proxyGroups": [],
                            "rules": [],
                            "warnings": [],
                            "contentSizeBytes": "10",
                            "contentSha256": content_hash,
                        },
                        "updatedUnixSeconds": "1",
                        "stateVersion": self._state_version(7),
                    }
                },
            ),
        )

        validate_fixture(request, FINGERPRINT)
        validate_fixture_pair_semantics((request, response))

        payload = json.loads(response.read_text(encoding="utf-8"))
        payload["execute"]["getProfileDetail"]["profile"]["contentSha256"] = 7
        response.write_text(json.dumps(payload), encoding="utf-8")
        with self.assertRaisesRegex(
            BridgeContractVerificationError,
            "changed its profile or content fence",
        ):
            validate_fixture_pair_semantics((request, response))

        payload["execute"]["getProfileDetail"]["profile"][
            "contentSha256"
        ] = content_hash
        payload["execute"]["getProfileDetail"]["contentSha256"] = content_hash
        response.write_text(json.dumps(payload), encoding="utf-8")
        with self.assertRaisesRegex(
            BridgeContractVerificationError,
            "may contain only",
        ):
            validate_fixture_pair_semantics((request, response))

        del payload["execute"]["getProfileDetail"]["contentSha256"]
        payload["execute"]["getProfileDetail"]["stateVersion"] = self._state_version(6)
        response.write_text(json.dumps(payload), encoding="utf-8")
        with self.assertRaisesRegex(
            BridgeContractVerificationError,
            "minimum StateVersion",
        ):
            validate_fixture_pair_semantics((request, response))

    def test_profile_import_and_save_require_matching_lease_descriptor_without_raw_content(
        self,
    ) -> None:
        descriptor = self._profile_content_descriptor()
        lease = self._profile_content_lease(descriptor)
        request = self._fixture(
            "import.request.json",
            self._request_envelope(
                "req-import",
                {
                    "importProfile": {
                        "sourceName": "profile.yaml",
                        "contentDescriptor": descriptor,
                    }
                },
                profile_content_lease=lease,
            ),
        )
        validate_fixture(request, FINGERPRINT)

        payload = json.loads(request.read_text(encoding="utf-8"))
        payload["execute"]["importProfile"]["content"] = "rules: []\n"
        request.write_text(json.dumps(payload), encoding="utf-8")
        with self.assertRaisesRegex(
            BridgeContractVerificationError, "must not carry raw content"
        ):
            validate_fixture(request, FINGERPRINT)

        payload["execute"]["importProfile"].pop("content")
        payload["execute"]["importProfile"]["contentDescriptor"] = dict(descriptor)
        payload["execute"]["importProfile"]["contentDescriptor"]["contentSha256"] = (
            "sha256:" + "b" * 64
        )
        request.write_text(json.dumps(payload), encoding="utf-8")
        with self.assertRaisesRegex(BridgeContractVerificationError, "does not match"):
            validate_fixture(request, FINGERPRINT)

        save = self._fixture(
            "save.request.json",
            self._request_envelope(
                "req-save",
                {
                    "saveProfile": {
                        "sourceName": "profile.yaml",
                        "contentDescriptor": descriptor,
                    }
                },
                mutation_ref=self._mutation_ref("OPERATION_SAVE_PROFILE"),
                profile_content_lease=lease,
            ),
        )
        validate_fixture(save, FINGERPRINT)
        save_payload = json.loads(save.read_text(encoding="utf-8"))
        save_payload.pop("profileContentLease")
        save.write_text(json.dumps(save_payload), encoding="utf-8")
        with self.assertRaisesRegex(BridgeContractVerificationError, "has no"):
            validate_fixture(save, FINGERPRINT)

    def test_put_profile_content_enforces_one_mib_descriptor_and_48_kib_chunks(
        self,
    ) -> None:
        raw = b"x" * (1024 * 1024)
        descriptor = self._profile_content_descriptor(
            size=len(raw),
            content_hash="sha256:" + hashlib.sha256(raw).hexdigest(),
        )
        lease = self._profile_content_lease(descriptor)
        begin = self._fixture(
            "put-begin.request.json",
            self._request_envelope(
                "req-put-begin",
                {"putProfileContent": {"begin": {"lease": lease}}},
            ),
        )
        validate_fixture(begin, FINGERPRINT)

        chunk = raw[: 48 * 1024]
        append_body = {
            "lease": lease,
            "offsetBytes": "0",
            "chunk": base64.b64encode(chunk).decode("ascii"),
            "chunkSha256": "sha256:" + hashlib.sha256(chunk).hexdigest(),
        }
        append = self._fixture(
            "put-append.request.json",
            self._request_envelope(
                "req-put-append",
                {"putProfileContent": {"append": append_body}},
            ),
        )
        validate_fixture(append, FINGERPRINT)

        oversized = b"x" * (48 * 1024 + 1)
        append_body["chunk"] = base64.b64encode(oversized).decode("ascii")
        append_body["chunkSha256"] = (
            "sha256:" + hashlib.sha256(oversized).hexdigest()
        )
        append.write_text(
            json.dumps(
                self._request_envelope(
                    "req-put-append",
                    {"putProfileContent": {"append": append_body}},
                )
            ),
            encoding="utf-8",
        )
        with self.assertRaisesRegex(BridgeContractVerificationError, "1..48 KiB"):
            validate_fixture(append, FINGERPRINT)

        too_large_descriptor = self._profile_content_descriptor(
            size=1024 * 1024 + 1
        )
        begin_payload = json.loads(begin.read_text(encoding="utf-8"))
        begin_payload["execute"]["putProfileContent"]["begin"]["lease"] = (
            self._profile_content_lease(too_large_descriptor)
        )
        begin.write_text(json.dumps(begin_payload), encoding="utf-8")
        with self.assertRaisesRegex(BridgeContractVerificationError, "1..1 MiB"):
            validate_fixture(begin, FINGERPRINT)

        ambiguous = self._fixture(
            "put-ambiguous.request.json",
            self._request_envelope(
                "req-put-ambiguous",
                {
                    "putProfileContent": {
                        "query": {"lease": lease},
                        "release": {"lease": lease},
                    }
                },
            ),
        )
        with self.assertRaisesRegex(BridgeContractVerificationError, "exactly one"):
            validate_fixture(ambiguous, FINGERPRINT)

    def test_profile_content_fixture_family_binds_one_exact_one_mib_lease(
        self,
    ) -> None:
        descriptor = self._profile_content_descriptor(size=1024 * 1024)
        lease = self._profile_content_lease(descriptor)
        fixtures = (
            self._fixture(
                "begin.request.json",
                self._request_envelope(
                    "req-put-begin",
                    {"putProfileContent": {"begin": {"lease": lease}}},
                ),
            ),
            self._fixture(
                "begin.response.json",
                self._response_envelope(
                    "req-put-begin",
                    {
                        "putProfileContent": {
                            "lease": lease,
                            "state": "PUT_PROFILE_CONTENT_STATE_UPLOADING",
                            "bytesReceived": "0",
                            "replayed": False,
                        }
                    },
                ),
            ),
            self._fixture(
                "finalize.request.json",
                self._request_envelope(
                    "req-put-finalize",
                    {"putProfileContent": {"finalize": {"lease": lease}}},
                ),
            ),
            self._fixture(
                "finalize.response.json",
                self._response_envelope(
                    "req-put-finalize",
                    {
                        "putProfileContent": {
                            "lease": lease,
                            "state": "PUT_PROFILE_CONTENT_STATE_COMPLETE",
                            "bytesReceived": str(1024 * 1024),
                            "replayed": False,
                        }
                    },
                ),
            ),
        )
        validate_profile_content_fixture_family(fixtures)
        validate_fixture_pair_semantics(fixtures)

        finalize_response = fixtures[-1]
        payload = json.loads(finalize_response.read_text(encoding="utf-8"))
        payload["execute"]["putProfileContent"]["lease"]["opaqueToken"] = "changed"
        finalize_response.write_text(json.dumps(payload), encoding="utf-8")
        with self.assertRaisesRegex(
            BridgeContractVerificationError, "changed its exact lease"
        ):
            validate_profile_content_fixture_family(fixtures)

    def test_negotiate_requires_requested_op125_with_bounded_chunk_transport(
        self,
    ) -> None:
        request = self._fixture(
            "negotiate.request.json",
            {
                "requestId": "req-negotiate",
                "negotiate": {
                    "requestedOperations": ["OPERATION_PUT_PROFILE_CONTENT"]
                },
            },
        )
        response_payload = {
            "requestId": "req-negotiate",
            "negotiate": {
                "operations": [
                    {
                        "operation": "OPERATION_PUT_PROFILE_CONTENT",
                        "owner": "OPERATION_OWNER_CORE",
                        "enabled": True,
                        "maxRequestBytes": 65536,
                        "maxResponseBytes": 4096,
                    }
                ]
            },
        }
        response = self._fixture("negotiate.response.json", response_payload)
        validate_fixture_pair_semantics((request, response))

        response_payload["negotiate"]["operations"][0]["maxRequestBytes"] = 49151
        response.write_text(json.dumps(response_payload), encoding="utf-8")
        with self.assertRaisesRegex(BridgeContractVerificationError, "48 KiB"):
            validate_fixture_pair_semantics((request, response))

        response_payload["negotiate"]["operations"] = []
        response.write_text(json.dumps(response_payload), encoding="utf-8")
        with self.assertRaisesRegex(BridgeContractVerificationError, "omitted"):
            validate_fixture_pair_semantics((request, response))

    def test_negotiate_requires_requested_op127_as_a_core_owned_read(self) -> None:
        request = self._fixture(
            "negotiate.request.json",
            {
                "requestId": "req-negotiate-op127",
                "negotiate": {
                    "requestedOperations": [
                        "OPERATION_LIST_RUNTIME_OBSERVATIONS"
                    ]
                },
            },
        )
        response_payload = {
            "requestId": "req-negotiate-op127",
            "negotiate": {
                "operations": [
                    {
                        "operation": "OPERATION_LIST_RUNTIME_OBSERVATIONS",
                        "owner": "OPERATION_OWNER_CORE",
                        "enabled": True,
                        "cancellable": False,
                        "maxRequestBytes": 65536,
                        "maxResponseBytes": 2097152,
                    }
                ]
            },
        }
        response = self._fixture("negotiate.response.json", response_payload)
        validate_fixture_pair_semantics((request, response))

        response_payload["negotiate"]["operations"][0]["owner"] = (
            "OPERATION_OWNER_PLATFORM_HOST"
        )
        response.write_text(json.dumps(response_payload), encoding="utf-8")
        with self.assertRaisesRegex(BridgeContractVerificationError, "Core-owned"):
            validate_fixture_pair_semantics((request, response))

        response_payload["negotiate"]["operations"] = []
        response.write_text(json.dumps(response_payload), encoding="utf-8")
        with self.assertRaisesRegex(BridgeContractVerificationError, "omitted"):
            validate_fixture_pair_semantics((request, response))

    def test_toolchain_version_is_required(self) -> None:
        with tempfile.TemporaryDirectory() as directory:
            path = Path(directory) / "toolchain.json"
            path.write_text(
                json.dumps({"descriptor_generator": {"version": "libprotoc 3.20.1"}}),
                encoding="utf-8",
            )
            self.assertEqual("libprotoc 3.20.1", expected_protoc_version(path))
            path.write_text("{}", encoding="utf-8")
            with self.assertRaises(BridgeContractVerificationError):
                expected_protoc_version(path)

    def _fixture(self, name: str, payload: dict[str, object]) -> Path:
        directory = tempfile.TemporaryDirectory()
        self.addCleanup(directory.cleanup)
        path = Path(directory.name) / name
        path.write_text(json.dumps(payload), encoding="utf-8")
        return path

    def _canonical_diagnostics_fixture_family(self) -> tuple[Path, ...]:
        directory = tempfile.TemporaryDirectory()
        self.addCleanup(directory.cleanup)
        source_directory = (
            Path(__file__).resolve().parents[2]
            / "contracts/netpilot/v1/testdata/export_diagnostics"
        )
        fixtures = []
        for source in sorted(source_directory.glob("*.json")):
            destination = Path(directory.name) / source.name
            destination.write_bytes(source.read_bytes())
            fixtures.append(destination)
        return tuple(fixtures)

    @staticmethod
    def _mutation_ref(
        operation: str, *, nonce: str = "1" * 32
    ) -> dict[str, object]:
        return {
            "logicalId": f"m1:1000:2000:{nonce}",
            "operation": operation,
            "payloadFingerprint": FINGERPRINT,
            "createdUnixMs": "1000",
            "expiresUnixMs": "2000",
        }

    @staticmethod
    def _activity_ref(
        operation_number: int,
        operation: str,
        payload_fingerprint: str,
    ) -> dict[str, object]:
        return {
            "logicalId": f"a1:{operation_number}:1000:2000:" + "1" * 32,
            "operation": operation,
            "payloadFingerprint": payload_fingerprint,
            "createdUnixMs": "1000",
            "expiresUnixMs": "2000",
        }

    @staticmethod
    def _profile_content_descriptor(
        *,
        size: int = len(b"rules: []\n"),
        content_hash: str | None = None,
    ) -> dict[str, object]:
        if content_hash is None:
            content_hash = "sha256:" + hashlib.sha256(b"rules: []\n").hexdigest()
        return {
            "contentSizeBytes": str(size),
            "contentSha256": content_hash,
        }

    @staticmethod
    def _profile_content_lease(
        descriptor: dict[str, object],
        *,
        token: str = "lease-profile-content-1",
    ) -> dict[str, object]:
        return {
            "opaqueToken": token,
            "descriptor": dict(descriptor),
            "createdUnixMs": "1000",
            "expiresUnixMs": "2000",
        }

    @staticmethod
    def _heartbeat_request() -> dict[str, object]:
        return {
            "sessionId": "session-1",
            "sequence": "1",
            "clientUnixMs": "1000",
            "tabIndex": 0,
            "busy": False,
            "busyPhase": "idle",
            "runtimeRefreshInProgress": False,
            "startupSelfTestInProgress": False,
            "exportDiagnosticsInProgress": False,
            "lifecycle": "UI_LIFECYCLE_STATE_RESUMED",
            "tunnelState": "TUNNEL_LIFECYCLE_STATE_RUNNING",
            "eventLoopLagMs": "0",
            "maxEventLoopLagMs": "0",
            "skippedCount": "0",
            "frameCount": "0",
            "frameSlowCount": "0",
            "frameFrozenCount": "0",
            "frameMaxBuildMs": "0",
            "frameMaxRasterMs": "0",
            "frameMaxTotalMs": "0",
            "frameLastSlowUnixMs": "0",
            "inputPointerDownCount": "0",
            "inputPointerUpCount": "0",
            "inputPointerCancelCount": "0",
            "inputLastPointerDownUnixMs": "0",
            "inputLastPointerUpUnixMs": "0",
            "inputLastPointerCancelUnixMs": "0",
            "inputLastPointerUnixMs": "0",
            "inputLastPointerKind": "UI_POINTER_EVENT_KIND_UP",
            "reason": "timer",
        }

    @staticmethod
    def _receipt(
        ref: dict[str, object],
        *,
        state: str = "MUTATION_STATE_COMMITTED",
    ) -> dict[str, object]:
        return {
            "ref": ref,
            "state": state,
            "stateVersion": BridgeContractCheckTest._state_version(2),
            "terminalUnixMs": "1500",
        }

    @staticmethod
    def _state_version(generation: int) -> dict[str, object]:
        return {
            "lineage": "s1:" + "1" * 32,
            "generation": str(generation),
        }

    @staticmethod
    def _runtime_evidence_provenance() -> dict[str, object]:
        return {
            "profileId": "profile-1",
            "tunnelSession": {
                "ref": {
                    "opaqueId": "1" * 64,
                    "generation": "1",
                },
                "revision": "1",
                "updatedUnixMs": "1000",
            },
            "tunnelArtifact": {
                "configSha256": "2" * 64,
                "sourceStateVersion": BridgeContractCheckTest._state_version(2),
                "smartRouting": True,
            },
            "producer": {
                "opaqueId": "rm1:" + "3" * 32,
                "generation": "1",
                "kind": "RUNTIME_EVIDENCE_PRODUCER_KIND_CONNECTION_MONITOR",
            },
        }

    @staticmethod
    def _tunnel_status() -> dict[str, object]:
        return {
            "lifecycle": {
                "state": "TUNNEL_LIFECYCLE_STATE_STOPPED",
                "session": {"absent": True},
                "hostStateVersion": {
                    "lineage": "h1:" + "1" * 32,
                    "generation": "1",
                },
                "artifactApply": {
                    "state": "TUNNEL_ARTIFACT_APPLY_STATE_NOT_REQUIRED",
                    "recoveryRequired": False,
                },
            },
            "runtime": {
                "transition": {"phase": "TUNNEL_TRANSITION_PHASE_IDLE"}
            },
        }

    @staticmethod
    def _host_execution_capability() -> dict[str, object]:
        return {
            "capabilityId": "netpilot.android.mihomo",
            "revision": 2,
            "platform": "PLATFORM_ANDROID",
            "ingressMode": "TUNNEL_ARTIFACT_INGRESS_MODE_TUN",
            "tun": {
                "addresses": [
                    "172.19.0.1/30",
                    "fdfe:dcba:9876::1/126",
                ],
                "mtu": 9000,
                "dnsCaptureMode": "TUNNEL_ARTIFACT_DNS_CAPTURE_MODE_HIJACK",
                "dnsAddresses": [
                    "172.19.0.2",
                    "fdfe:dcba:9876::2",
                ],
                "autoRoute": True,
                "strictRoute": True,
                "stack": "system",
            },
            "routeAutoDetectInterface": True,
            "ruleSetPolicy": "TUNNEL_ARTIFACT_RULE_SET_POLICY_ENGINE_MANAGED_REMOTE",
            "ownerRuleResolution": "TUNNEL_ARTIFACT_OWNER_RULE_RESOLUTION_UNAVAILABLE",
        }

    @staticmethod
    def _request_envelope(
        request_id: str,
        execute: dict[str, object],
        *,
        mutation_ref: dict[str, object] | None = None,
        profile_content_lease: dict[str, object] | None = None,
    ) -> dict[str, object]:
        envelope: dict[str, object] = {
            "protocolVersion": 1,
            "schemaFingerprint": FINGERPRINT,
            "requestId": request_id,
            "deadlineUnixMs": "3000",
            "execute": execute,
        }
        if mutation_ref is not None:
            envelope["mutationRef"] = mutation_ref
        if profile_content_lease is not None:
            envelope["profileContentLease"] = profile_content_lease
        return envelope

    @staticmethod
    def _response_envelope(
        request_id: str, execute: dict[str, object]
    ) -> dict[str, object]:
        return {
            "protocolVersion": 1,
            "schemaFingerprint": FINGERPRINT,
            "requestId": request_id,
            "completedUnixMs": "1500",
            "execute": execute,
        }


if __name__ == "__main__":
    unittest.main()
