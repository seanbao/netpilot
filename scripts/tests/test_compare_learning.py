import json
from pathlib import Path
import re
import unittest

from scripts.compare_learning import LINK_REQUIRED, REQUIRED, compare


ROOT = Path(__file__).resolve().parents[2]


def dump(pid=17, **counters):
    assert counters.keys() <= REQUIRED
    return "\n".join([f"SERVICE test pid={pid}", "ignored=private.example"] +
                     [f"  {key}={counters.get(key, 0)}" for key in sorted(REQUIRED)])


class LearningSummaryTest(unittest.TestCase):
    def test_matches_host_and_control_owners(self):
        base = ROOT / "ui/flutter/android/app/src/main/kotlin/app/netpilot/android"
        service = (base / "NetpilotVpnService.kt").read_text()
        host = (base / "AndroidNetworkLearning.kt").read_text()
        exposed = set(re.findall(r'"([A-Za-z]+)"', service + host))
        self.assertFalse(REQUIRED - exposed)
        for prefix in ("learningHost", "tcpTLS", "learningShadow"):
            self.assertEqual({name for name in REQUIRED if name.startswith(prefix)},
                             {name for name in exposed if name.startswith(prefix)})
        core = (ROOT / "internal/appservice/enhancement_learning_counts.go").read_text()
        counters = set(re.findall(r'dst\["(learning[A-Za-z]+)"\] = funnel\.', core))
        self.assertEqual(len(counters), 60)
        self.assertTrue(counters <= REQUIRED)

    def test_egress_and_raw_close_overlap(self):
        result = compare(dump(), dump(
            learningTCPClosed=2, learningCloseFailed=2, learningShortClosed=1, learningShortNoProof=1,
            learningTransportTerminal=2, learningTransportPeerStopEOF=1, learningTransportRecovered=1,
            learningTransportRacePeerStop=1, learningTransportPeerReset=1,
            learningTransportQUIC=1, learningTransportShared=1, learningTransportReused=1,
            learningTransportProxy=1, learningTransportIPFour=1, learningTransportWifi=1,
            learningTransportSuppressed=1, learningTransportQUICRTTMicros=25000,
            learningTransportReusedRTTMicros=25000, learningTransportHit=2, learningTransportMiss=1,
            tcpTransportPilotPrimary=1, tcpTransportPilotHandoffMicros=17000))
        link = result["window"]["egress"]
        self.assertEqual(link["raw_close_errors_with_recovered_short"], 1)
        self.assertEqual(link["timings"]["QUIC"]["rtt"]["mean_ms"], 25)
        self.assertEqual(link["opening_arms"]["pilot"]["handoff"]["mean_ms"], 17)
        self.assertIsNone(link["opening_arms"]["control"]["handoff"]["mean_ms"])
        self.assertEqual(link["prediction_accuracy_on_resolved"], 0.666667)
        for broken in [dict(learningTransportRecovered=1), dict(learningTransportStopAfterDown=1),
                       dict(learningTransportPeerStopLate=1),
                       dict(learningTransportTerminal=1),
                       dict(learningTransportTCP=1), dict(learningTransportHit=1, learningTransportRaceHit=2)]:
            with self.assertRaises(ValueError):
                compare(dump(), dump(**broken))

    def test_legacy_pair_is_supported_but_partial_sensors_are_not(self):
        old = "\n".join(line for line in dump().splitlines() if line.strip().partition("=")[0] not in LINK_REQUIRED | {"learningTransportStopAfterDown", "learningTransportPeerStopLate"})
        self.assertIsNone(compare(old, old)["window"]["egress"])
        with self.assertRaises(ValueError):
            compare(old, dump())
        with self.assertRaises(ValueError):
            compare(old, old + "\nlearningTransportQUIC=0")

    def test_empty_window_has_no_estimates_or_identifiers(self):
        report = compare(dump(), dump())
        window = report["window"]
        self.assertTrue(all(value is None for value in window["ratios"].values()))
        self.assertIsNone(window["qualified_timing"]["first_down"]["p95_ms"])
        self.assertIsNone(window["tls"]["offered_h2"]["first_down"]["mean_ms"])
        self.assertIsNone(window["peer_wait_lower_bound"]["mean_ms"])
        self.assertIsNone(report["process_through_end"]["shadow_share_of_decisive_reviews"])
        self.assertIsNone(report["process_through_end"]["shadow_recovery_committed_per_queued"])
        for key in ("mean_ms", "p50_ms", "p95_ms"):
            self.assertIsNone(window["shadow_write_timing"][key])
        for row in window["network_publications_by_transport"].values():
            self.assertTrue(all(value is None for value in row["ratios"].values()))
        self.assertNotIn("private.example", json.dumps(report))
        self.assertNotIn("pid", json.dumps(report))

    def test_independent_denominators_and_timing_intervals(self):
        report = compare(dump(), dump(
            learningTCPVisits=50, learningColdVisits=20, learningNoProofVisits=15, learningRestoredVisits=7,
            learningExactLookups=15, learningExactHit=10, learningExactRanked=7, learningExactAdopted=4,
            learningTCPClosed=40, learningCloseFailed=1, learningShortClosed=30, learningShortNoProof=10,
            learningShortEligible=20, learningShortOneSided=8, learningShortInsufficient=7, learningShortPaired=5,
            learningShortTargets=10, learningPairedTargets=2, learningTLSRaces=10, learningTLSRepeated=3,
            learningTargetsExpired=5, learningTargetsEvicted=3, tcpHelloOverlapWrites=8, tcpHelloOverlapBytes=8192,
            learningFirstWithinFifty=4, learningFirstWithinHundred=6, learningFirstWithinQuarter=8,
            learningFirstWithinThree=1, learningFirstLonger=1, learningBlockWithinHalf=1, learningPayloadLonger=1,
            tcpTLSStreamObserved=2, tcpTLSHtwoObserved=2, tcpTLSPSKObserved=2, tcpTLSPSKLongWait=1,
            tcpTLSPSKLongWaitMicros=85000, tcpTLSStreamLongWait=1, tcpTLSStreamLongWaitMicros=85000,
            tcpTLSPeerBound=2, tcpTLSPeerBoundMicros=90000))
        window = report["window"]
        ratios = window["ratios"]
        self.assertEqual(ratios["exact_hit_per_lookup"], 0.666667)
        self.assertEqual(ratios["paired_per_eligible_short_close"], 0.25)
        self.assertEqual(ratios["repeat_per_observed_race"], 0.3)
        self.assertEqual(ratios["eviction_per_removal"], 0.375)
        self.assertEqual(report["process_through_end"]["paired_target_fraction"], 0.2)
        first = window["qualified_timing"]["first_down"]
        self.assertEqual(first["samples"], 20)
        self.assertEqual(first["p50_ms"], {"above": 50, "at_most": 100})
        self.assertEqual(first["p95_ms"], {"above": 1000, "at_most": 3000})
        self.assertEqual(window["qualified_timing"]["first_512_KiB"]["p95_ms"], {"above": 3000, "at_most": None})
        self.assertEqual(window["extra_work"]["HelloOverlapBytes"], 8192)
        self.assertEqual(window["tls"]["offered_psk"]["long_stream_wait"]["mean_ms"], 85)
        self.assertEqual(window["peer_wait_lower_bound"]["mean_ms"], 45)

    def test_late_adoption_and_coverage_use_process_population(self):
        start = dict(learningTCPVisits=2, learningColdVisits=2, learningExactLookups=2, learningExactHit=2,
                     learningExactRanked=2, learningShortTargets=4, tcpTLSStreamObserved=1)
        report = compare(dump(**start), dump(**start, learningExactAdopted=1, learningPairedTargets=3,
                                            tcpTLSStreamPayload=1, tcpTLSStreamPayloadMicros=980000))
        self.assertEqual(report["process_through_end"]["paired_target_fraction"], 0.75)
        self.assertEqual(report["process_through_end"]["exact_adoption_per_ranked"], 0.5)
        self.assertEqual(report["window"]["tls"]["all"]["first_512_KiB"]["mean_ms"], 980)
        self.assertIsNone(report["window"]["ratios"]["exact_hit_per_lookup"])

    def test_host_transitions_and_shadow_comparisons_have_independent_counts(self):
        report = compare(dump(), dump(
            learningHostReady=6, learningHostProofUnsupported=1, learningHostProofUnavailable=1,
            learningHostProofPresent=4, learningHostProofStable=2, learningHostProofChanged=1,
            learningHostCapabilitiesChanged=1, learningHostEnvironmentMatch=1, learningHostEnvironmentWeak=2,
            learningHostEnvironmentCold=2, learningHostEnvironmentUnavailable=1,
            learningHostWifiReady=3, learningHostWifiEnvironmentMatch=1, learningHostWifiEnvironmentWeak=2,
            learningHostCellularReady=2, learningHostCellularEnvironmentCold=2,
            learningHostOtherReady=1, learningHostOtherEnvironmentUnavailable=1,
            learningShadowEligible=10, learningShadowExact=2, learningShadowSimilar=3,
            learningShadowPaired=1, learningShadowSibling=2, learningShadowAbstain=2,
            learningShadowAgree=6, learningShadowDisagree=2, learningShadowObserved=6,
            learningShadowWeak=2, learningShadowMedium=5, learningShadowStrong=1, learningShadowBelowFloor=1,
            learningShadowDisagreeClosed=2, learningShadowDisagreeMatched=1,
            learningShadowMatched=5, learningShadowFast=2, learningShadowSlow=1, learningShadowFailed=1))
        ratios = report["window"]["ratios"]
        self.assertEqual(ratios["proof_changed_per_comparable"], 0.333333)
        self.assertEqual(ratios["weak_per_environment_revisit"], 0.666667)
        self.assertEqual(ratios["shadow_proposal_per_eligible"], 0.8)
        self.assertEqual(ratios["shadow_agreement_per_proposal"], 0.75)
        self.assertEqual(ratios["shadow_carrier_match_per_observed"], 0.833333)
        self.assertEqual(ratios["shadow_below_floor_per_abstention"], 0.5)
        self.assertEqual(ratios["shadow_disagreement_match_per_closed"], 0.5)
        shadow = report["window"]["shadow"]
        self.assertEqual([shadow[k] for k in ("Weak", "Medium", "Strong")], [2, 5, 1])
        groups = report["window"]["network_publications_by_transport"]
        self.assertEqual(groups["wifi"]["Ready"], 3)
        self.assertEqual(groups["wifi"]["ratios"]["revisit_per_ready"], 1)
        self.assertEqual(groups["wifi"]["ratios"]["weak_per_environment_revisit"], 0.666667)
        self.assertEqual(groups["cellular"]["ratios"]["cold_per_ready"], 1)
        self.assertIsNone(groups["cellular"]["ratios"]["weak_per_environment_revisit"])
        self.assertEqual(groups["other"]["ratios"]["unavailable_per_ready"], 1)

    def test_shadow_write_rates_use_completed_batches_and_rows_separately(self):
        report = compare(dump(), dump(
            learningShadowWriteAttempts=21, learningShadowWriteCommitted=11, learningShadowWriteNoop=1,
            learningShadowWriteBusy=4, learningShadowWriteStale=3, learningShadowWriteFailed=1,
            learningShadowWriteWorkerBusy=1, learningShadowWriteConnectionBusy=1, learningShadowWriteStateBusy=1,
            learningShadowWriteBudget=1, learningShadowWriteViewChanged=1, learningShadowWriteBaseChanged=1,
            learningShadowWriteIneligible=1, learningShadowWriteMicros=160000, learningShadowWriteWithinOne=2,
            learningShadowWriteWithinFive=10, learningShadowWriteWithinTwenty=6, learningShadowWriteOverTwenty=2,
            learningShadowWriteRows=36, learningShadowWriteDroppedRows=12, learningShadowWriteVetoDropped=3))
        window = report["window"]
        shadow = window["shadow"]
        self.assertEqual([shadow[k] for k in ("WriteBusy", "WriteStale", "WriteFailed")], [4, 3, 1])
        self.assertEqual(shadow["WriteVetoDropped"], 3)
        for reason in ("WorkerBusy", "ConnectionBusy", "StateBusy", "Budget", "ViewChanged", "BaseChanged", "Ineligible"):
            self.assertEqual(shadow["Write" + reason], 1)
        self.assertEqual(report["process_through_end"]["shadow_write_in_flight"], 1)
        self.assertEqual(window["ratios"]["shadow_write_committed_per_completed"], 0.55)
        self.assertEqual(window["ratios"]["shadow_write_dropped_per_row"], 0.333333)
        timing = window["shadow_write_timing"]
        self.assertEqual(timing["samples"], 20)
        self.assertEqual(timing["total_us"], 160000)
        self.assertEqual(timing["mean_ms"], 8)
        self.assertEqual(timing["counts"], [2, 10, 6, 2])
        self.assertEqual(timing["bucket_upper_ms"], (1, 5, 20, None))
        self.assertEqual(timing["p50_ms"], {"above": 1, "at_most": 5})
        self.assertEqual(timing["p95_ms"], {"above": 20, "at_most": None})

    def test_shadow_writes_and_recovery_can_span_windows(self):
        started = dump(learningShadowWriteAttempts=1, learningShadowRecoveryQueued=2)
        pending = compare(dump(), started)
        self.assertEqual(pending["process_through_end"]["shadow_write_in_flight"], 1)
        self.assertIsNone(pending["window"]["ratios"]["shadow_write_committed_per_completed"])
        self.assertIsNone(pending["window"]["ratios"]["shadow_write_dropped_per_row"])
        self.assertEqual(pending["window"]["shadow"]["WriteFailed"], 0)
        finished = dump(learningShadowWriteAttempts=1, learningShadowRecoveryQueued=2,
                        learningShadowRecoveryCommitted=1, learningShadowWriteCommitted=1,
                        learningShadowWriteRows=2, learningShadowWriteMicros=8000, learningShadowWriteWithinTwenty=1)
        report = compare(started, finished)
        window = report["window"]
        self.assertEqual(window["shadow"]["WriteAttempts"], 0)
        self.assertEqual(window["shadow"]["RecoveryQueued"], 0)
        self.assertEqual(window["ratios"]["shadow_write_committed_per_completed"], 1)
        self.assertEqual(window["ratios"]["shadow_write_dropped_per_row"], 0)
        self.assertEqual(window["shadow_write_timing"]["p50_ms"], {"above": 5, "at_most": 20})
        self.assertEqual(report["process_through_end"]["shadow_write_in_flight"], 0)
        self.assertEqual(report["process_through_end"]["shadow_recovery_committed_per_queued"], 0.5)

    def test_rejects_inconsistent_shadow_write_counts(self):
        completed = dict(learningShadowWriteAttempts=1, learningShadowWriteBusy=1, learningShadowWriteWorkerBusy=1,
                         learningShadowWriteWithinOne=1, learningShadowWriteMicros=700,
                         learningShadowWriteRows=1, learningShadowWriteDroppedRows=1)
        for changes in [
            dict(learningShadowWriteAttempts=0),
            dict(learningShadowWriteBudget=1),
            dict(learningShadowWriteWorkerBusy=0),
            dict(learningShadowWriteIneligible=1),
            dict(learningShadowWriteWithinOne=0),
            dict(learningShadowWriteWithinFive=1),
            dict(learningShadowWriteDroppedRows=2),
            dict(learningShadowWriteVetoDropped=2),
            dict(learningShadowRecoveryCommitted=1),
        ]:
            with self.subTest(changes=changes), self.assertRaises(ValueError):
                compare(dump(), dump(**{**completed, **changes}))

    def test_late_closes_and_independent_reviews_do_not_share_window_denominators(self):
        proposals = dict(learningShadowEligible=5, learningShadowExact=5, learningShadowMedium=5,
                         learningShadowDisagree=5)
        before = dump(**proposals, learningShadowObserved=4, learningShadowDisagreeClosed=4,
                      learningShadowReviewQueued=4, learningShadowReviewShadow=1)
        after = dump(**proposals, learningShadowObserved=5, learningShadowDisagreeClosed=5,
                     learningShadowMatched=1, learningShadowDisagreeMatched=1, learningShadowReviewQueued=5,
                     learningShadowReviewShadow=2, learningShadowReviewRank=1, learningShadowReviewOther=2)
        report = compare(before, after)
        window = report["window"]
        self.assertEqual(window["shadow"]["Disagree"], 0)
        self.assertEqual(window["shadow"]["ReviewQueued"], 1)
        self.assertEqual(window["shadow"]["ReviewShadow"], 1)
        self.assertEqual(window["shadow"]["ReviewOther"], 2)
        self.assertEqual(window["ratios"]["shadow_disagreement_match_per_closed"], 1)
        self.assertIsNone(window["ratios"]["shadow_agreement_per_proposal"])
        self.assertFalse(any("review" in key for key in window["ratios"]))
        self.assertEqual(report["process_through_end"]["shadow_decisive_reviews"], 3)
        self.assertEqual(report["process_through_end"]["shadow_share_of_decisive_reviews"], 0.666667)

    def test_rejects_inconsistent_groups_and_shadow_subsets(self):
        for changes in [
            dict(learningHostReady=1, learningHostProofPresent=1, learningHostEnvironmentCold=1,
                 learningHostWifiReady=1, learningHostCellularEnvironmentCold=1),
            dict(learningHostReady=1, learningHostProofPresent=1, learningHostEnvironmentCold=1,
                 learningHostWifiReady=1, learningHostWifiEnvironmentWeak=1),
            dict(learningShadowEligible=1, learningShadowAgree=1, learningShadowExact=1),
            dict(learningShadowEligible=1, learningShadowAbstain=1, learningShadowBelowFloor=2),
            dict(learningShadowDisagreeMatched=1, learningShadowObserved=1, learningShadowMatched=1),
            dict(learningShadowObserved=1, learningShadowDisagreeClosed=1),
            dict(learningShadowReviewQueued=1),
            dict(learningShadowReviewOther=1),
        ]:
            with self.subTest(changes=changes), self.assertRaises(ValueError):
                compare(dump(), dump(**changes))

    def test_rejects_incomplete_malformed_or_inconsistent_snapshots(self):
        for finish in [dump(pid=2), dump().rsplit("\n", 1)[0], dump() + "\nlearningTCPVisits=20",
                       dump().replace("learningTLSRaces=0", "learningTLSRaces=private.example"),
                       dump(learningTCPVisits=1), dump(learningTCPVisits=2, learningHostProofPresent=1),
                       dump(learningTCPVisits=2, learningShortEligible=1),
                       dump(learningTCPVisits=2, learningShadowEligible=1),
                       dump(learningTCPVisits=2, learningExactAdopted=1),
                       dump(learningTCPVisits=2, tcpTLSHtwoBlockMicros=5)]:
            with self.assertRaises(ValueError) as error:
                compare(dump(learningTCPVisits=2), finish)
            self.assertNotIn("private.example", str(error.exception))


if __name__ == "__main__":
    unittest.main()
