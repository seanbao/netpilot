"""Fragment/tamper tests only. Synthetic DTOs never prove an actual E4e run."""
from copy import deepcopy
from pathlib import Path
import tempfile
import unittest
from unittest.mock import patch

from scripts.targetlab import verify_scoped_e4e_independent_report as v


class ScopedE4eIndependentReportTest(unittest.TestCase):
    def initial_absence_fixture(self):
        identity = "sha256:" + "a" * 64
        registry = {"RegistryIdentity": "0x1234", "Clock": 0, "LegacyEntryIDs": [], "ScopedEntryIDs": [],
                    "TrialIdentitySHA256": identity, "OriginalAccountFound": False}
        grants = {"ProfileID": "fragment-profile", "ConfigurationRevision": "config", "CollectionRevision": "collection",
                  "Slots": [], "SlotRevisions": {}}
        evidence = {"phase": "negative-baselines", "before_registry": registry, "after_registry": deepcopy(registry),
                    "before_runtime_config": {"state": 1}, "after_runtime_config": {"state": 1},
                    "before_grants": grants, "after_grants": deepcopy(grants),
                    "actual_read_diagnostics": [{"Stage": "account_missing_or_mismatch", "TrialIdentitySHA256": identity,
                                                   "SourceKnown": True, "SourceCurrent": True, "AccountChecked": True,
                                                   "BudgetLockAcquired": True, "AccountFound": False}]}
        proof = {"confirmed_permission": deepcopy(grants), "resources": []}
        return evidence, {"snapshot_unix_ms": 1000}, {"current": {"source_current": True}}, proof, {"IdentitySHA256": identity}

    def test_initial_registry_absence_preserves_unknown_not_zero_quota(self):
        evidence, page, transfer, proof, trial = self.initial_absence_fixture()
        v.validate_initial_account_absence(evidence, page, transfer, proof, trial, True)
        for field, value in (("OriginalAccountFound", True), ("ScopedEntryIDs", [trial["IdentitySHA256"]])):
            bad = deepcopy(evidence)
            bad["before_registry"][field] = bad["after_registry"][field] = value
            with self.assertRaises(v.Rejected):
                v.validate_initial_account_absence(bad, page, transfer, proof, trial, True)
        with self.assertRaises(v.Rejected):
            v.validate_initial_account_absence(evidence, page, {"current": {"source_current": True, "trial": {"used_connections": 0}}}, proof, trial, True)
        bad = deepcopy(evidence)
        bad["actual_read_diagnostics"][0]["AccountFound"] = True
        with self.assertRaises(v.Rejected):
            v.validate_initial_account_absence(bad, page, transfer, proof, trial, True)

    def test_initial_read_may_not_change_registry_clock_configuration_or_grants(self):
        evidence, page, transfer, proof, trial = self.initial_absence_fixture()
        for field in ("after_registry", "after_runtime_config", "after_grants"):
            bad = deepcopy(evidence)
            bad[field]["changed"] = True
            with self.assertRaises(v.Rejected):
                v.validate_initial_account_absence(bad, page, transfer, proof, trial, True)
        bad = deepcopy(evidence)
        bad["phase"] = "negative-warm"
        with self.assertRaises(v.Rejected):
            v.validate_initial_account_absence(bad, page, transfer, proof, trial, True)

    def test_initial_absence_cannot_follow_an_actual_trial_resource(self):
        evidence, page, transfer, proof, trial = self.initial_absence_fixture()
        proof["resources"] = [{"FinishedUnixNS": 999_000_000, "ActualSelection": {
            "ActualAttemptLane": "trial_candidate", "TrialIdentitySHA256": trial["IdentitySHA256"]}}]
        with self.assertRaises(v.Rejected):
            v.validate_initial_account_absence(evidence, page, transfer, proof, trial, True)

    def test_application_initial_unissued_metadata_is_not_an_account(self):
        evidence, page, _, proof, _ = self.initial_absence_fixture()
        evidence["before_registry"]["TrialIdentitySHA256"] = evidence["after_registry"]["TrialIdentitySHA256"] = ""
        evidence["actual_read_diagnostics"] = [{"Stage": "source_only"}]
        v.validate_initial_account_absence(evidence, page, None, proof, {"IdentitySHA256": ""}, False)
        with self.assertRaises(v.Rejected):
            v.validate_initial_account_absence(evidence, page, {"trial": {"identity_sha256": "fabricated"}}, proof, {"IdentitySHA256": ""}, False)

    def test_original_negative_contract_is_not_a_positive_gain_contract(self):
        raw = (v.REPO / "scripts" / v.NEGATIVE_CONTRACT[0]).read_bytes()
        for scenario in v.NEGATIVE_CONDITIONS:
            spec = v.validate_contract(raw, "proxy_to_direct", scenario)
            self.assertEqual(spec["schema_version"], 3)
            self.assertEqual(spec["arms"], list(v.ARMS))
            self.assertEqual(spec["minimum_warm_median_reduction_percent"], 0)
            self.assertEqual(spec["maximum_warm_regression_percent"], 10)
            self.assertEqual(sum(len(v.ids_for(a, scenario)) for a in v.ARMS) * 20, 540)
        for direction, scenario in (("direct_to_proxy", "equal_paths"), ("proxy_to_direct", "other")):
            with self.assertRaises(v.Rejected):
                v.validate_contract(raw, direction, scenario)
        with self.assertRaises(v.Rejected):
            v.validate_contract(raw, "proxy_to_direct")

    def test_negative_default_ten_resources_keep_three_comparison_GETs(self):
        ids = v.ids_for("default_netpilot", "application_limited")
        self.assertEqual(len(ids), 10)
        self.assertTrue(all(f"learning-comparison-{i}" in ids for i in range(3)))
        self.assertFalse(any(i.startswith("learning-trial-") for i in ids))
        self.assertEqual(v.ids_for("default_netpilot"), v.MAIN_IDS + ("other-cold", "other-warm", "held-original"))

    def test_application_limited_pause_is_real_65_reads_not_posthoc_padding(self):
        row = {"id": "cold", "host": "download.example", "elapsed_ms": 9000,
               "application_read_pause_count": 65, "application_read_pause_ns": 8_125_000_000}
        body = {"StartedUnixNS": 1, "FinishedUnixNS": 9_000_000_001}
        v.validate_pacing(row, body, "application_limited")
        for changed in (dict(row, application_read_pause_count=64), dict(row, application_read_pause_ns=8_124_999_999),
                        dict(row, application_read_pause_ns=9_000_000_000), dict(row, application_read_pause_count=True)):
            with self.assertRaises(v.Rejected):
                v.validate_pacing(changed, body, "application_limited")
        with self.assertRaises(v.Rejected):
            v.validate_pacing(row, body, "equal_paths")
        with self.assertRaises(v.Rejected):
            v.validate_pacing(dict(row, id="held-original"), body, "application_limited")

    def test_negative_equivalence_and_regression_preserve_all_arm_denominator(self):
        spec = v.validate_contract((v.REPO / "scripts" / v.NEGATIVE_CONTRACT[0]).read_bytes(), "proxy_to_direct", "equal_paths")
        rows = [{"block": 1, "arm": a, "cold": {"elapsed_ms": 1000}, "warm": {"elapsed_ms": 1000}} for a in v.ARMS]
        _, metrics = v.negative_medians(rows, spec, 1)
        self.assertEqual(metrics["warm_regression_percent"]["original_yaml"], 0)
        bad = deepcopy(rows)
        next(r for r in bad if r["arm"] == "default_netpilot")["warm"]["elapsed_ms"] = 1101
        with self.assertRaises(v.Rejected):
            v.negative_medians(bad, spec, 1)
        with self.assertRaises(v.Rejected):
            v.negative_medians(rows[:-1], spec, 1)

    def test_legitimate_equal_comparison_is_not_false_preference(self):
        trial = {"IdentitySHA256": "sha256:" + "a" * 64, "BaselineIdentity": "baseline", "CandidateIdentity": "candidate",
                 "IssuedAtUnixMS": 100, "ValidUntilUnixMS": 60100, "MaxNewConnections": 3, "MaxConcurrentConnections": 1, "DialTimeoutMS": 1000}
        comparison = {"BaselineSamples": 3, "CandidateSamples": 3, "BaselineUpperBPS": 100,
                      "CandidateLowerBPS": 100, "RequestedDestinationRelation": "same_requested_destination",
                      "ObservedAtUnixMS": 1000, "ValidUntilUnixMS": 2000}
        proof = {"negative_decisions": [{"Label": "negative-warm", "Trial": trial, "Comparison": comparison,
                                          "ComparisonIdentitySHA256": "sha256:" + "b" * 64}]}
        transfer = {"state": "comparison_ready", "comparison_identity_sha256": "sha256:" + "b" * 64,
                    "trial": {"identity_sha256": trial["IdentitySHA256"], "baseline_identity": "baseline", "candidate_identity": "candidate",
                              "issued_at_unix_ms": 100, "valid_until_unix_ms": 60100, "max_new_connections": 3,
                              "max_concurrent_connections": 1, "dial_timeout_ms": 1000},
                    "current": {"trial": {"identity_sha256": trial["IdentitySHA256"], "used_connections": 3,
                                            "active_connections": 0, "remaining_connections": 0}},
                    "adoptions": [{"selection": {"rank_basis": "highest_weighted_score"}}]}
        v.validate_negative_page("negative-warm", {}, transfer, proof, trial, [f"learning-comparison-{i}" for i in range(3)])
        bad = deepcopy(transfer)
        bad["adoptions"][0]["selection"]["rank_basis"] = "target_transfer_preferred"
        with self.assertRaises(v.Rejected):
            v.validate_negative_page("negative-warm", {}, bad, proof, trial, [f"learning-comparison-{i}" for i in range(3)])
        bad = deepcopy(transfer)
        bad["current"]["trial"]["remaining_connections"] = 1
        with self.assertRaises(v.Rejected):
            v.validate_negative_page("negative-warm", {}, bad, proof, trial, [f"learning-comparison-{i}" for i in range(3)])
        for budget in (None, {}):
            bad = deepcopy(transfer)
            bad["current"]["trial"] = budget
            with self.assertRaises((KeyError, TypeError, v.Rejected)):
                v.validate_negative_page("negative-warm", {}, bad, proof, trial, [f"learning-comparison-{i}" for i in range(3)])
        with self.assertRaises(v.Rejected):
            v.validate_negative_page("negative-warm", {}, None, proof, trial, [])

    def test_original_contracts_and_budgets_are_exact(self):
        for direction, (name, _) in v.CONTRACTS.items():
            raw = (v.REPO / "scripts" / name).read_bytes()
            spec = v.validate_contract(raw, direction)
            self.assertEqual(spec["body_bytes"], 1081344)
            self.assertEqual(spec["minimum_valid_samples_per_arm_phase"], 20)
            self.assertEqual(len(spec["arms"]), 6 if direction == "direct_to_proxy" else 5)
            with self.assertRaises(v.Rejected):
                v.validate_contract(raw + b" ", direction)

    def test_direction_permissions_never_infer_other_groups(self):
        for direction in v.CONTRACTS:
            good = v.expected_permission(direction, named=True)
            v.validate_permission(good, direction, named=True)
            for field in ("within_original_group", "direct_to_proxy", "proxy_to_direct", "active_probe", "hedge"):
                bad = deepcopy(good)
                bad[field] = not bad[field]
                with self.subTest(direction=direction, field=field):
                    with self.assertRaises(v.Rejected):
                        v.validate_permission(bad, direction, named=True)
            bad = deepcopy(good)
            bad["other_group_names"] = ["FOREIGN"]
            with self.assertRaises(v.Rejected):
                v.validate_permission(bad, direction, named=True)
            for missing in good:
                bad = deepcopy(good)
                del bad[missing]
                if direction == "proxy_to_direct" and missing == "other_group_names":
                    v.validate_permission(bad, direction, named=True)
                else:
                    with self.assertRaises(v.Rejected):
                        v.validate_permission(bad, direction, named=True)

    def test_held_path_is_actual_control_engine_original(self):
        self.assertEqual(v.held_path("native_direct", "proxy_to_direct"), "DIRECT")
        self.assertEqual(v.held_path("native_proxy", "direct_to_proxy"), "AUTO")
        self.assertEqual(v.held_path("default_netpilot", "proxy_to_direct"), "AUTO")
        self.assertEqual(v.held_path("default_netpilot", "direct_to_proxy"), "DIRECT")
        self.assertEqual(v.held_path("native_fallback", "direct_to_proxy"), "DIRECT")

    def test_build_info_omitted_empty_values_never_infer_race_or_tags(self):
        settings = v.build_settings([{"Key": "CGO_LDFLAGS"}, {"Key": "-race", "Value": "true"}])
        self.assertEqual(settings, {"CGO_LDFLAGS": "", "-race": "true"})
        self.assertNotIn("-tags", settings)
        for rows in ([{"Key": "-race"}, {"Key": "-race", "Value": "true"}],
                     [{"Key": "-race", "Value": True}], [{"Value": "true"}],
                     [{"Key": "-race", "Other": "true"}]):
            with self.assertRaises(v.Rejected):
                v.build_settings(rows)

    def test_trial_budget_not_reissued_or_unbounded(self):
        good = {"MaxNewConnections": 3, "MaxConcurrentConnections": 1, "DialTimeoutMS": 1000,
                "IdentitySHA256": "sha256:" + "a" * 64, "IssuedAtUnixMS": 100, "ValidUntilUnixMS": 60100}
        self.assertEqual(v.validate_original_trial(good), good["IdentitySHA256"])
        for field, value in (("MaxNewConnections", 4), ("MaxConcurrentConnections", 2),
                             ("DialTimeoutMS", 1500), ("ValidUntilUnixMS", 100), ("IdentitySHA256", "label")):
            bad = dict(good, **{field: value})
            with self.subTest(field=field):
                with self.assertRaises(v.Rejected):
                    v.validate_original_trial(bad)

    def test_rule_scope_cannot_be_global_target_or_another_rule(self):
        expected = {"kind": "Domain", "value": "download.example"}
        v.scope_equal({"kind": "rule", "rule": expected}, expected)
        for bad in ({"kind": "all_rules", "rule": expected}, {"kind": "target", "rule": expected},
                    {"kind": "rule", "rule": {"kind": "Domain", "value": "proxy-only.example"}},
                    {"kind": "rule", "rule": expected, "group": {"name": "AUTO"}}):
            with self.assertRaises(v.Rejected):
                v.scope_equal(bad, expected)

    def test_cost_counters_and_types_fail_closed(self):
        before = {k: 1 for k in ("user_us", "system_us", "max_rss_kib", "open_fds", "loopback_receive_bytes", "loopback_transmit_bytes")}
        good = {"cost_before": before, "cost_after": dict(before)}
        v.validate_cost(good)
        for key in ("user_us", "system_us", "loopback_receive_bytes", "loopback_transmit_bytes"):
            bad = deepcopy(good)
            bad["cost_after"][key] = 0
            with self.assertRaises(v.Rejected):
                v.validate_cost(bad)
        bad = deepcopy(good)
        bad["cost_after"]["user_us"] = True
        with self.assertRaises(v.Rejected):
            v.validate_cost(bad)

    def test_elapsed_ms_is_bound_to_actual_completed_resource_times(self):
        started = 1700000000000000000
        finished = started + 4100000000
        cert = b"synthetic DER fragment; crypto is mocked only for this timing test"
        receipt = {"id": "warm", "host": "download.example", "bytes": len(v.BODY),
                   "sha256": v.sha(v.BODY), "elapsed_ms": 4100}
        resource = {"ID": "warm", "Host": "download.example", "BodyBytes": len(v.BODY),
                    "BodySHA256": v.sha(v.BODY), "BodyFile": "warm.actual-client-body",
                    "PeerCertificateFile": "warm.peer-certificate.der", "PeerCertificateSHA256": v.sha(cert),
                    "VerifiedServerName": "download.example", "ActualTLSVersion": 0x0304,
                    "StartedUnixNS": started, "FinishedUnixNS": finished,
                    "RequestDeadlineUnixNS": started + 24000000000,
                    "HTTPStatus": 200, "HTTPContentLength": len(v.BODY), "ResponseEOF": True,
                    "ApplicationLocal": "pipe", "ApplicationRemote": "pipe"}
        process = {"started_unix_ns": started - 1, "finished_unix_ns": finished + 1}
        with patch.object(v, "raw_file", side_effect=lambda directory, name, limit: v.BODY if name.endswith("actual-client-body") else cert), \
                patch.object(v, "certificate_host"):
            v.validate_resource_metadata(resource, receipt, Path("/unused-synthetic"), process)
            with self.assertRaises(v.Rejected):
                v.validate_resource_metadata(resource, dict(receipt, elapsed_ms=2000), Path("/unused-synthetic"), process)

    def test_actual_baseline_zero_catalog_not_a_claimed_boolean(self):
        good = {"baseline_profiles_before": {"profiles": []}, "baseline_profiles_after": {"profiles": []},
                "baseline_grant_catalog_empty": True}
        v.validate_baseline(good)
        for bad in (dict(good, baseline_profiles_before={"profiles": [{"id": "foreign"}]}),
                    dict(good, current_scoped_authority={"permission": True}),
                    dict(good, native_core_events=[{"success": True}]),
                    dict(good, trial_ids=["renewed"])):
            with self.assertRaises(v.Rejected):
                v.validate_baseline(bad)

    def test_no_partial_denominator_or_fake_gain(self):
        spec = v.validate_contract((v.REPO / "scripts" / v.CONTRACTS["proxy_to_direct"][0]).read_bytes(), "proxy_to_direct")
        rows = []
        for name in spec["arms"]:
            rows.append({"block": 1, "arm": name, "direction": "proxy_to_direct",
                         "cold": {"elapsed_ms": 4000 if name in ("raw_direct", "native_direct") else 8000},
                         "warm": {"elapsed_ms": 4000 if name in ("raw_direct", "native_direct", "default_netpilot") else 8000}})
        _, gains = v.gains_and_calibration(rows, spec, 1)
        self.assertEqual(gains["original_yaml"], 50)
        bad = deepcopy(rows)
        next(a for a in bad if a["arm"] == "default_netpilot")["warm"]["elapsed_ms"] = 7000
        with self.assertRaises(v.Rejected):
            v.gains_and_calibration(bad, spec, 1)
        bad = deepcopy(rows)
        next(a for a in bad if a["arm"] == "raw_direct")["cold"]["elapsed_ms"] = 7000
        with self.assertRaises(v.Rejected):
            v.gains_and_calibration(bad, spec, 1)
        with self.assertRaises((KeyError, v.Rejected)):
            v.gains_and_calibration(rows[:-1], spec, 1)

    def test_owned_file_escape_missing_symlink_and_bound_rejected(self):
        with tempfile.TemporaryDirectory() as temp:
            directory = Path(temp)
            (directory / "body").write_bytes(b"test")
            self.assertEqual(v.raw_file(directory, "body"), b"test")
            (directory / "link").symlink_to(directory / "body")
            for name, limit in (("../body", 8), ("/body", 8), ("missing", 8), ("link", 8), ("body", 3)):
                with self.subTest(name=name):
                    with self.assertRaises(v.Rejected):
                        v.raw_file(directory, name, limit)

    def test_actual_loopback_namespace_pid_and_exit_not_scalar_success(self):
        process = {"actual_pid": 100, "network_namespace": "net:[123]", "interfaces": [{"name": "lo", "addresses": v.ADDRESSES}],
                   "started_unix_ns": 20, "finished_unix_ns": 30}
        arm = {"actual_process": process, "run_id": "a" * 16}
        child = {"actual_pid": 100, "exit_code": 0, "run_id": "a" * 16, "started_unix_ns": 10, "finished_unix_ns": 40,
                 "argv": ["unshare", "-Urn", "sh", "-eu", "-c", "ip link set lo up\n" +
                          "".join("ip addr add " + ip + "/32 dev lo\n" for ip in
                                  ("198.51.100.10", "198.51.100.11", "198.51.100.20", "198.51.100.21", "198.51.100.53")) +
                          'exec "$@"', "netpilot-e4e-independent", "/owned/test-binary",
                          "-test.run=^TestE4EIndependentNativeArms$", "-test.v"]}
        preflight = {"parent_namespace": "net:[456]", "test_binary": "/owned/test-binary",
                     "actual_parent_pid": 200, "run_started_unix_ns": 5, "run_finished_unix_ns": 45}
        v.validate_process(arm, child, preflight)
        for key, value in (("actual_pid", 101), ("exit_code", 1), ("run_id", "b" * 16), ("argv", ["sh"])):
            with self.assertRaises(v.Rejected):
                v.validate_process(arm, dict(child, **{key: value}), preflight)
        bad = deepcopy(arm)
        bad["actual_process"]["network_namespace"] = preflight["parent_namespace"]
        with self.assertRaises(v.Rejected):
            v.validate_process(bad, child, preflight)
        for invalid in (0, True, 200):
            bad = deepcopy(arm)
            bad["actual_process"]["actual_pid"] = invalid
            with self.assertRaises(v.Rejected):
                v.validate_process(bad, dict(child, actual_pid=invalid), preflight)

    def test_opaque_flow_cannot_be_swapped_into_another_resource_window(self):
        resource = {"StartedUnixNS": 100, "FinishedUnixNS": 200}
        good = {"actual_core_flow_admitted": True, "started_unix_ns": 110, "observed_unix_ns": 190}
        v.validate_flow_window(good, resource)
        for bad in (dict(good, started_unix_ns=99), dict(good, observed_unix_ns=201),
                    dict(good, observed_unix_ns=109), dict(good, started_unix_ns=True)):
            with self.assertRaises(v.Rejected):
                v.validate_flow_window(bad, resource)
        with self.assertRaises(v.Rejected):
            v.validate_flow_window(good, {"StartedUnixNS": 210, "FinishedUnixNS": 300})
        v.validate_flow_window({"actual_core_flow_admitted": False, "started_unix_ns": 0, "observed_unix_ns": 0}, resource)

    def test_native_trial_actual_and_core_ranked_selection_remain_distinct(self):
        native = {"RankBasis": "transfer_trial_collecting", "RankSelectedCandidateIdentity": "baseline",
                  "SelectedCandidateIdentity": "candidate", "ActualAttemptLane": "trial_candidate",
                  "ComparisonIdentitySHA256": "", "TrialIdentitySHA256": "trial"}
        projected = v.native_selection_projection(native, "candidate")
        self.assertEqual(projected["SelectedCandidateIdentity"], "baseline")
        self.assertEqual(projected["TrialIdentitySHA256"], "trial")
        with self.assertRaises(v.Rejected):
            v.native_selection_projection(dict(native, SelectedCandidateIdentity="foreign"), "candidate")
        with self.assertRaises(v.Rejected):
            v.native_selection_projection({k: value for k, value in native.items() if k != "RankSelectedCandidateIdentity"}, "candidate")

    def test_prebusiness_direct_timing_is_not_a_fabricated_passive_flow(self):
        row = {"kind": "target_tcp_connected", "adapter_chain": ["DIRECT"], "started_unix_ns": 0,
               "observed_unix_ns": 0, "requested_address": "", "download_bytes": 0, "upload_bytes": 0,
               "actual_native_flow_retained": False}
        v.validate_prebusiness_trace(row)
        v.validate_prebusiness_trace(dict(row, kind="adapter_return", adapter_chain=["test-node", "AUTO"]))
        for bad in (dict(row, kind="unknown"), dict(row, adapter_chain=["test-node", "AUTO"]),
                    dict(row, download_bytes=1), dict(row, observed_unix_ns=1),
                    dict(row, actual_native_flow_retained=True)):
            with self.assertRaises(v.Rejected):
                v.validate_prebusiness_trace(bad)

    def test_descriptor_unknown_wire_and_duplicate_singular_rejected(self):
        protocol = v.Protocol((v.REPO / "contracts/netpilot/v1/schema.pb").read_bytes())
        # protocol_version field1 varint repeated; no synthetic native Current.
        with self.assertRaises(v.Rejected):
            protocol.decode("RequestEnvelope", bytes((8, 1, 8, 1)))
        with self.assertRaises(v.Rejected):
            protocol.decode("RequestEnvelope", bytes((248, 127, 1)))

    def test_missing_parent_fixture_or_default_only_never_awards_acceptance(self):
        with tempfile.TemporaryDirectory() as temp:
            result = v.verify(Path(temp), v.REPO, audit_smoke=True)
        self.assertFalse(result["accepted_full_batch"])
        self.assertFalse(result["android_accepted"])
        self.assertFalse(result["whole_goal_complete"])
        self.assertTrue(result["errors"])

    def test_corrupt_json_duplicate_keys_rejected(self):
        with self.assertRaises(v.Rejected):
            v.json_bytes(b'{"accepted_full_batch":false,"accepted_full_batch":true}')


if __name__ == "__main__":
    unittest.main()
