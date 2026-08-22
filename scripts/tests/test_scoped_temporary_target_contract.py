"""Unit projection controls, not native/binary fixture producer evidence."""
import copy
import unittest

from scripts.scoped_temporary_target_contract import (
    ScopedTemporaryTargetContractError as Invalid,
    validate_scoped_temporary_context,
    validate_scoped_temporary_record,
    validate_scoped_temporary_target_pair,
    validate_scoped_temporary_target_request,
)


NOW = 1_800_000_000_000
SHA = "sha256:" + "a"*64
NEXT_SHA = "sha256:" + "b"*64
TARGET = {"kind": "domain", "value": "example.com", "port": 443, "protocol": "tcp", "family": "any"}
VERSION = {"lineage": "s1:"+"a"*32, "generation": "1"}


def candidate(ref="branch:original"):
    return {"candidateReference": ref, "direction": "proxy", "rootName": "AUTO", "rootRuntimeIdentity": "rn1:"+"a"*32,
            "leafName": "n1", "adapterChain": ["n1", "AUTO"]}


def context(selected=True, narrowed=False):
    pub = {"ownerEpoch": "owner:actual", "artifactSha256": SHA, "nativeEpoch": "1", "ruleRevision": "rules:actual", "proxyRevision": "proxies:actual"}
    grant = {"profileId": "profile-one", "profileContentSha256": SHA, "configurationRevision": SHA, "recordId": "egr1:"+"a"*32,
             "recordRevision": "1", "recordSha256": SHA, "collectionRevision": SHA, "slotRevision": SHA, "scopeSha256": SHA,
             "catalogIdentitySha256": SHA, "publication": copy.deepcopy(pub), "issuedAtUnixMs": str(NOW-5), "validUntilUnixMs": str(NOW+20000)}
    result = {"schemaVersion": 1, "grant": grant, "captureReference": "native-child:actual", "observationReference": "observed:actual",
              "target": copy.deepcopy(TARGET), "ruleSpace": "main", "actualRuleIndex": 0, "ruleFingerprint": SHA,
              "originalAdapter": "AUTO", "networkContextId": "network:actual", "dnsContextId": "dns:actual", "publication": pub,
              "issuedAtUnixMs": str(NOW-4), "validUntilUnixMs": str(NOW+10000), "candidates": [candidate()],
              "observation": {"attemptReference": "original:actual", "startedAtUnixMs": str(NOW-9), "settledAtUnixMs": str(NOW-6),
                              "dialOutcome": "failed", "originalDestinationIp": "93.184.216.34", "destinationIp": "93.184.216.34"},
              "hostSource": "explicit", "hostConfidence": "observed", "originalCandidateReference": "branch:original", "originalDirection": "proxy",
              "catalogCaptureId": "catalog:actual", "enhancementCaptureId": "enhancement:actual", "originalObservedAtUnixMs": str(NOW-10),
              "observationValidUntilUnixMs": str(NOW+29990)}
    if selected:
        result["selectedCandidate"] = candidate("branch:selected" if narrowed else "branch:original")
        if narrowed:
            result["candidates"] = [copy.deepcopy(result["selectedCandidate"])]
    return result


def preview(selected=True):
    request = {"profileId": "profile-one", "expectedConfigurationRevision": SHA, "expectedSlotRevision": SHA,
               "scoped": {"expectedStateVersion": copy.deepcopy(VERSION), "catalogIdentitySha256": SHA, "observationReference": "observed:actual",
                          "target": copy.deepcopy(TARGET), "grantRecordId": "egr1:"+"a"*32, "grantRecordRevision": "1", "grantRecordSha256": SHA, "grantSlotRevision": SHA}}
    response = {"profileId": "profile-one", "sourceStateVersion": copy.deepcopy(VERSION), "slotRevision": SHA, "durationSeconds": 900,
                "appliesToNewConnections": True, "scoped": context(selected)}
    if selected:
        request["selectedCandidateReference"] = "branch:original"
        response.update(previewId="ttrp1:"+"a"*32, previewSha256=SHA, previewValidUntilUnixMs=str(NOW+9000))
    return request, response


def record(state="active", uses=True):
    scoped = {"schemaVersion": 1, "recordId": "ttr1:"+"a"*32, "revision": "10", "identitySha256": SHA, "profileId": "profile-one",
              "createdAtUnixMs": str(NOW), "expiresAtUnixMs": str(NOW+900000), "source": context(narrowed=True)}
    result = {"recordId": scoped["recordId"], "recordRevision": "10" if state == "active" else "11", "recordSha256": SHA, "slotRevision": SHA,
              "state": "RUNTIME_TEMPORARY_TARGET_ROUTE_STATE_"+state.upper(), "reasonCode": "temporary_"+state, "mode": "exclusive_path",
              "createdAtUnixMs": scoped["createdAtUnixMs"], "expiresAtUnixMs": scoped["expiresAtUnixMs"], "scoped": scoped,
              "executionStatus": {"state": "RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_UNAVAILABLE", "reasonCode": "native_execution_not_observed", "observedAtUnixMs": str(NOW+60000)}}
    if uses:
        result["scopedRecentUses"] = [{"schemaVersion": 1, "attemptReference": "actual-long-body", "recordId": scoped["recordId"], "recordRevision": "10",
                                     "recordSha256": SHA, "startedAtUnixMs": str(NOW+100), "settledAtUnixMs": str(NOW+50000), "dialOutcome": "returned_connection",
                                     "candidateReference": "branch:selected", "adapterChain": ["n1", "AUTO"], "originalDestinationIp": "93.184.216.34", "destinationIp": "93.184.216.34",
                                     "uploadBytes": str((1 << 64)-1), "downloadBytes": str((1 << 64)-1)}]
    return result


class ScopedTemporaryTargetContractTest(unittest.TestCase):
    def test_normal_current_preview_and_readonly_choices_are_projection_only(self):
        for selected in (False, True):
            q, r = preview(selected)
            before = copy.deepcopy((q, r))
            validate_scoped_temporary_target_pair("previewRuntimeTemporaryTargetRoute", q, r, completed_unix_ms=NOW)
            self.assertEqual(before, (q, r))
        # The original actual request settled before this child metadata minted.
        self.assertLess(int(r["scoped"]["observation"]["settledAtUnixMs"]), int(r["scoped"]["issuedAtUnixMs"]))

    def test_request_rejects_every_legacy_or_asserted_authority_arm(self):
        q, _ = preview()
        for field in ("observation", "selectedPath", "verifiedComparisonIdentitySha256", "nativeHandle", "permissions", "targetPlans", "scopeEpoch"):
            bad = copy.deepcopy(q); bad[field] = {}
            with self.subTest(field=field), self.assertRaises(Invalid): validate_scoped_temporary_target_request("previewRuntimeTemporaryTargetRoute", bad)
        for field in ("rule", "bindingOrdinal", "dnsContextId", "lease", "observedAtUnixMs"):
            bad = copy.deepcopy(q); bad["scoped"][field] = {}
            with self.subTest(field=field), self.assertRaises(Invalid): validate_scoped_temporary_target_request("previewRuntimeTemporaryTargetRoute", bad)

    def test_exact_target_grant_and_selected_candidate_correlation(self):
        q, r = preview()
        mutations = (
            lambda x: x["scoped"]["target"].update(port=8443),
            lambda x: x["scoped"]["target"].update(protocol="udp"),
            lambda x: x["scoped"]["target"].update(family="ipv4"),
            lambda x: x["scoped"]["grant"].update(recordRevision="2"),
            lambda x: x["scoped"]["grant"].update(slotRevision=NEXT_SHA),
            lambda x: x["scoped"]["selectedCandidate"].update(candidateReference="borrowed"),
            lambda x: x["scoped"].update(observationReference="different"),
            lambda x: x.update(authority={}),
        )
        for mutate in mutations:
            bad = copy.deepcopy(r); mutate(bad)
            with self.assertRaises(Invalid): validate_scoped_temporary_target_pair("previewRuntimeTemporaryTargetRoute", q, bad, completed_unix_ms=NOW)

    def test_no_readonly_apply_lease_or_reissued_deadline(self):
        q, r = preview(False)
        for field, value in (("previewId", "ttrp1:"+"a"*32), ("previewSha256", SHA), ("previewValidUntilUnixMs", str(NOW+1))):
            bad = copy.deepcopy(r); bad[field] = value
            with self.assertRaises(Invalid): validate_scoped_temporary_target_pair("previewRuntimeTemporaryTargetRoute", q, bad, completed_unix_ms=NOW)
        q, r = preview()
        for until in (NOW, NOW+10001, NOW+40000):
            bad = copy.deepcopy(r); bad["previewValidUntilUnixMs"] = str(until)
            with self.assertRaises(Invalid): validate_scoped_temporary_target_pair("previewRuntimeTemporaryTargetRoute", q, bad, completed_unix_ms=NOW)
        bad = copy.deepcopy(r); bad["scoped"]["observationValidUntilUnixMs"] = str(NOW+40000)
        with self.assertRaises(Invalid): validate_scoped_temporary_target_pair("previewRuntimeTemporaryTargetRoute", q, bad)

    def test_real_rule_index_zero_is_present_and_not_ordinal_guess(self):
        value = context(); value["bindingOrdinal"] = 7
        validate_scoped_temporary_context(value, at_unix_ms=NOW)
        value.pop("actualRuleIndex")
        with self.assertRaises(Invalid): validate_scoped_temporary_context(value)

    def test_plain_leaf_and_real_generation_rows_have_independent_bounds(self):
        value = context(); validate_scoped_temporary_context(value)
        c = value["candidates"][0]
        c["generations"] = [{"objectIdentity": "real-object", "childIdentity": "real-child", "generation": str((1 << 64)-1)}]
        value["selectedCandidate"] = copy.deepcopy(c); validate_scoped_temporary_context(value)
        for field in ("generations", "adapterChain"):
            bad = copy.deepcopy(value); bad["candidates"][0][field] *= 9; bad["selectedCandidate"] = copy.deepcopy(bad["candidates"][0])
            with self.assertRaises(Invalid): validate_scoped_temporary_context(bad)
        bad = copy.deepcopy(value); bad["candidates"][0]["generations"][0]["generation"] = "0"
        with self.assertRaises(Invalid): validate_scoped_temporary_context(bad)

    def test_uint64_exact_decimal_and_bool_float_overflow_rejected(self):
        q, _ = preview()
        for value in (True, 1.0, "01", "+1", "1e3", "-1", str(1 << 64)):
            bad = copy.deepcopy(q); bad["scoped"]["grantRecordRevision"] = value
            with self.subTest(value=value), self.assertRaises(Invalid): validate_scoped_temporary_target_request("previewRuntimeTemporaryTargetRoute", bad)
        value = record(); validate_scoped_temporary_record(value, observed_at_unix_ms=NOW+60000, temporary_routes_epoch="10")
        value["scopedRecentUses"][0]["downloadBytes"] = str(1 << 64)
        with self.assertRaises(Invalid): validate_scoped_temporary_record(value, observed_at_unix_ms=NOW+60000, temporary_routes_epoch="10")

    def test_historical_source_and_long_complete_use_do_not_become_current(self):
        for state in ("active", "revoked", "expired", "invalidated"):
            value = record(state)
            validate_scoped_temporary_record(value, observed_at_unix_ms=NOW+60000, temporary_routes_epoch="11")
        with self.assertRaises(Invalid): validate_scoped_temporary_context(context(), at_unix_ms=NOW+60000)
        value = record("revoked"); value["scopedRecentUses"][0]["recordRevision"] = "11"
        with self.assertRaises(Invalid): validate_scoped_temporary_record(value, observed_at_unix_ms=NOW+60000, temporary_routes_epoch="11")

    def test_actual_use_exact_id_hash_actor_chain_and_time(self):
        value = record()
        for field, replacement in (("recordId", "ttr1:"+"b"*32), ("recordSha256", NEXT_SHA), ("candidateReference", "borrowed"),
                                   ("adapterChain", ["other", "AUTO"]), ("startedAtUnixMs", str(NOW+900000)), ("settledAtUnixMs", str(NOW+60001))):
            bad = copy.deepcopy(value); bad["scopedRecentUses"][0][field] = replacement
            with self.subTest(field=field), self.assertRaises(Invalid): validate_scoped_temporary_record(bad, observed_at_unix_ms=NOW+60000, temporary_routes_epoch="10")
        bad = copy.deepcopy(value); bad["scopedRecentUses"] *= 2
        with self.assertRaises(Invalid): validate_scoped_temporary_record(bad, observed_at_unix_ms=NOW+60000, temporary_routes_epoch="10")

    def test_desired_active_is_not_installation_and_no_legacy_snapshot(self):
        value = record()
        status = {"state": "RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_CONFIRMED_ACTIVE", "reasonCode": "native_current_record_installed",
                  "observedAtUnixMs": str(NOW+60000), "temporaryRoutesEpoch": "10", "recordId": value["recordId"], "recordRevision": "10",
                  "recordIdentitySha256": SHA, "ownerEpoch": "owner:actual", "installationReference": "original-installed-holder"}
        value["executionStatus"] = status
        validate_scoped_temporary_record(value, observed_at_unix_ms=NOW+60000, temporary_routes_epoch="10")
        for mutate in (lambda x: x["executionStatus"].pop("installationReference"), lambda x: x["executionStatus"].update(recordRevision="11"),
                       lambda x: x["executionStatus"].update(snapshotSha256=SHA), lambda x: x["executionStatus"].update(ownerEpoch="different"),
                       lambda x: x["executionStatus"].update(temporaryRoutesEpoch="9"), lambda x: x.update(state="RUNTIME_TEMPORARY_TARGET_ROUTE_STATE_REVOKED", recordRevision="11")):
            bad = copy.deepcopy(value); mutate(bad)
            with self.assertRaises(Invalid): validate_scoped_temporary_record(bad, observed_at_unix_ms=NOW+60000, temporary_routes_epoch="10")

    def test_profile_list_exact_filter_and_empty_slot_receipt(self):
        q = {"targetSlot": {"profileId": "profile-one", "target": copy.deepcopy(TARGET)}}
        r = {"profileId": "profile-one", "sourceStateVersion": copy.deepcopy(VERSION), "configurationRevision": SHA, "slotRevision": SHA,
             "temporaryRoutesEpoch": "10", "observedAtUnixMs": str(NOW+60000), "complete": True, "records": [record()]}
        validate_scoped_temporary_target_pair("readRuntimeTemporaryTargetRoute", q, r)
        bad = copy.deepcopy(r); bad["records"][0]["scoped"]["source"]["target"]["port"] = 8443
        with self.assertRaises(Invalid): validate_scoped_temporary_target_pair("readRuntimeTemporaryTargetRoute", q, bad)
        r.pop("records"); r["emptySlotExecutionStatus"] = {"state": "RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_CONFIRMED_INACTIVE", "reasonCode": "native_slot_empty", "observedAtUnixMs": str(NOW+60000), "temporaryRoutesEpoch": "10", "ownerEpoch": "owner:actual", "installationReference": "actual-empty-holder"}
        validate_scoped_temporary_target_pair("readRuntimeTemporaryTargetRoute", q, r)
        r["emptySlotExecutionStatus"].pop("installationReference")
        with self.assertRaises(Invalid): validate_scoped_temporary_target_pair("readRuntimeTemporaryTargetRoute", q, r)

    def test_completed_exact_address_scope_cannot_be_dropped_or_invented(self):
        q, r = preview(); q["comparisonReference"] = "original-native-comparison"
        r["scoped"]["verifiedAddresses"] = [{"address": "93.184.216.34", "verificationIdentitySha256": SHA, "verifiedAtUnixMs": str(NOW-5), "validUntilUnixMs": str(NOW+5000)}]
        validate_scoped_temporary_target_pair("previewRuntimeTemporaryTargetRoute", q, r, completed_unix_ms=NOW)
        bad = copy.deepcopy(r); bad["scoped"]["verifiedAddresses"] = []
        with self.assertRaises(Invalid): validate_scoped_temporary_target_pair("previewRuntimeTemporaryTargetRoute", q, bad)
        q.pop("comparisonReference")
        with self.assertRaises(Invalid): validate_scoped_temporary_target_pair("previewRuntimeTemporaryTargetRoute", q, r)

    def test_committed_result_is_desired_only_and_exact_revoke(self):
        q = {"profileId": "profile-one", "previewId": "ttrp1:"+"a"*32, "previewSha256": SHA, "expectedSlotRevision": SHA}
        result = {"profileId": "profile-one", "recordId": "ttr1:"+"a"*32, "recordRevision": "10", "recordSha256": SHA,
                  "slotRevision": NEXT_SHA, "expiresAtUnixMs": str(NOW+900000), "temporaryRoutesEpoch": "10", "state": "RUNTIME_TEMPORARY_TARGET_ROUTE_STATE_ACTIVE", "appliesToNewConnections": True}
        r = {"profileId": "profile-one", "mutation": {"ref": {"logicalId": "same-original-ref"}, "state": "MUTATION_STATE_COMMITTED", "stateVersion": copy.deepcopy(VERSION), "terminalUnixMs": str(NOW)}, "result": result}
        validate_scoped_temporary_target_pair("applyRuntimeTemporaryTargetRoute", q, r)
        bad = copy.deepcopy(r); bad["result"]["executionCurrent"] = True
        with self.assertRaises(Invalid): validate_scoped_temporary_target_pair("applyRuntimeTemporaryTargetRoute", q, bad)
        revoke = {"profileId": "profile-one", "recordId": result["recordId"], "expectedRecordRevision": "10", "expectedRecordSha256": SHA, "expectedSlotRevision": SHA}
        r["result"].update(recordRevision="11", temporaryRoutesEpoch="11", state="RUNTIME_TEMPORARY_TARGET_ROUTE_STATE_REVOKED")
        validate_scoped_temporary_target_pair("revokeRuntimeTemporaryTargetRoute", revoke, r)
        r["result"]["recordSha256"] = NEXT_SHA
        with self.assertRaises(Invalid): validate_scoped_temporary_target_pair("revokeRuntimeTemporaryTargetRoute", revoke, r)

    def test_other_target_epoch_does_not_downgrade_this_actual_holder(self):
        value = record("revoked")
        value["executionStatus"] = {"state": "RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_CONFIRMED_INACTIVE", "reasonCode": "native_record_not_active",
                                  "observedAtUnixMs": str(NOW+60000), "temporaryRoutesEpoch": "11", "recordId": value["recordId"], "recordRevision": "10",
                                  "recordIdentitySha256": SHA, "ownerEpoch": "owner:actual", "installationReference": "actual-empty-new-holder"}
        validate_scoped_temporary_record(value, observed_at_unix_ms=NOW+60000, temporary_routes_epoch="20")
        value["executionStatus"].update(temporaryRoutesEpoch="10")
        with self.assertRaises(Invalid): validate_scoped_temporary_record(value, observed_at_unix_ms=NOW+60000, temporary_routes_epoch="20")
        value = record()
        value["executionStatus"] = {"state": "RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_CONFIRMED_ACTIVE", "reasonCode": "native_current_record_installed",
                                  "observedAtUnixMs": str(NOW+60000), "temporaryRoutesEpoch": "10", "recordId": value["recordId"], "recordRevision": "10",
                                  "recordIdentitySha256": SHA, "ownerEpoch": "owner:actual", "installationReference": "actual-original-holder"}
        validate_scoped_temporary_record(value, observed_at_unix_ms=NOW+60000, temporary_routes_epoch="20")
        value["executionStatus"]["observedAtUnixMs"] = str(NOW+65001)
        with self.assertRaises(Invalid): validate_scoped_temporary_record(value, observed_at_unix_ms=NOW+60000, temporary_routes_epoch="20")

    def test_literal_target_has_actual_destination_source_not_explicit_domain_provenance(self):
        value = context()
        value["target"] = {"kind": "ipv4", "value": "93.184.216.34", "port": 443, "protocol": "tcp", "family": "ipv4"}
        value["hostSource"] = "destination_ip"
        validate_scoped_temporary_context(value)
        for field, wrong in (("hostSource", "explicit"), ("hostConfidence", "current_mapping"), ("dnsValidUntilUnixMs", str(NOW+10000))):
            bad = copy.deepcopy(value); bad[field] = wrong
            with self.assertRaises(Invalid): validate_scoped_temporary_context(bad)

    def test_global_use_history_64_not_report_batch_128(self):
        q = {"profileId": "profile-one"}
        r = {"profileId": "profile-one", "sourceStateVersion": copy.deepcopy(VERSION), "configurationRevision": SHA,
             "temporaryRoutesEpoch": "20", "observedAtUnixMs": str(NOW+60000), "complete": True, "records": []}
        for index in range(9):
            item = record(); item["recordId"] = item["scoped"]["recordId"] = "ttr1:"+format(index, "032x")
            item["scoped"]["source"]["target"]["value"] = f"target{index}.example"
            use = item["scopedRecentUses"][0]; use["recordId"] = item["recordId"]
            item["scopedRecentUses"] = [dict(use, attemptReference=f"actual-{index}-{n}") for n in range(8)]
            r["records"].append(item)
        with self.assertRaises(Invalid): validate_scoped_temporary_target_pair("readRuntimeTemporaryTargetRoute", q, r)
        r["records"].pop()
        validate_scoped_temporary_target_pair("readRuntimeTemporaryTargetRoute", q, r)

    def test_query_matches_original_temp_journal_ref_without_installation_claim(self):
        ref = {"logicalId": "original-ref", "operation": "OPERATION_APPLY_RUNTIME_TEMPORARY_TARGET_ROUTE", "payloadFingerprint": SHA,
               "createdUnixMs": str(NOW-1000), "expiresUnixMs": str(NOW+10000)}
        q = {"ref": ref}
        result = {"profileId": "profile-one", "recordId": "ttr1:"+"a"*32, "recordRevision": "10", "recordSha256": SHA, "slotRevision": SHA,
                  "expiresAtUnixMs": str(NOW+900000), "temporaryRoutesEpoch": "10", "state": "RUNTIME_TEMPORARY_TARGET_ROUTE_STATE_ACTIVE", "appliesToNewConnections": True}
        r = {"receipt": {"ref": copy.deepcopy(ref), "state": "MUTATION_STATE_COMMITTED", "stateVersion": copy.deepcopy(VERSION), "terminalUnixMs": str(NOW)},
             "committedProfileId": "profile-one", "temporaryTargetRoute": result}
        validate_scoped_temporary_target_pair("queryMutation", q, r)
        bad = copy.deepcopy(r); bad["receipt"]["ref"]["payloadFingerprint"] = NEXT_SHA
        with self.assertRaises(Invalid): validate_scoped_temporary_target_pair("queryMutation", q, bad)
        bad = copy.deepcopy(r); bad["temporaryTargetRoute"]["installationReference"] = "asserted-installed"
        with self.assertRaises(Invalid): validate_scoped_temporary_target_pair("queryMutation", q, bad)


if __name__ == "__main__":
    unittest.main()
