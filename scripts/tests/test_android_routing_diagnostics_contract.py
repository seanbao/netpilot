"""The device view must expose only the anonymous integer counters owned by Go."""
from pathlib import Path
import re
import unittest


ROOT = Path(__file__).resolve().parents[2]


class RoutingDiagnosticsContractTest(unittest.TestCase):
    def test_process_statistics_are_an_explicit_closed_set(self):
        service = (ROOT / "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/NetpilotVpnService.kt").read_text()
        dump = service.split('args.singleOrNull() != "routing-stats"', 1)[1].split('internal fun ', 1)[0]
        literals = dump.split('for (name in listOf(', 1)[1].split(')) {', 1)[0]
        self.assertRegex(literals, r'\A\s*(?:"[a-zA-Z]+",\s*)+\Z')
        fields = re.findall(r'"([a-zA-Z]+)"', literals)
        learning = (ROOT / "internal/appservice/enhancement_learning_counts.go").read_text()
        learning += (ROOT / "internal/appservice/learning_shadow.go").read_text()
        learning += (ROOT / "internal/appservice/transport_counts.go").read_text()
        native = (ROOT / "mobile/mihomo/route_observation_counts.go").read_text()
        review = (ROOT / "third_party/mihomo/tunnel/route_selection_counts.go").read_text()
        underlay = (ROOT / "third_party/mihomo/listener/sing_tun/underlay_handoff.go").read_text()
        relay = (ROOT / "third_party/mihomo/listener/sing_tun/dns.go").read_text()
        monitor = (ROOT / "third_party/mihomo/tunnel/statistic/connection_monitor.go").read_text()
        keys = re.findall(r'(?:dst|stats)\["([a-zA-Z]+)"\] = .*?\.Load\(\)', learning + native + review + underlay + relay + monitor)
        # All row dispositions come from the same immutable control-turn snapshot.
        snapshot_keys = re.findall(r'dst\["([a-zA-Z]+)"\] = (?:totals|last)\.[a-zA-Z]+', learning)
        self.assertEqual({name for name in snapshot_keys if name.startswith("learningRows")},
                         {"learningRows" + key for key in ("Original", "Submitted", "Resubmitted", "Pending", "Confirmed",
                                                           "Returned", "Expired", "Withdrawn", "Rejected", "Unconfirmed")})
        recent = re.findall(r'dst\["(learningRecentQueued[a-zA-Z]+)"\] = [a-zA-Z]+', learning)
        self.assertCountEqual(recent, ["learningRecentQueuedBatches", "learningRecentQueuedMaxWaitMicros",
                                       "learningRecentQueuedUnconfirmed"])
        races = re.findall(r'dst\["(tcpPlainDial[a-zA-Z]+)"\]', review)
        self.assertCountEqual(races, ["tcpPlainDialDirectWon", "tcpPlainDialProxyWon", "tcpPlainDialRaced"])
        self.assertIn("= direct, proxy, direct+proxy", review)
        keys.extend(races)
        keys.extend(recent)
        keys.extend(snapshot_keys)
        # The tunnel returns four atomic counts in a single assignment.
        grouped = re.findall(r'(?m)^\s*(stats\[.+?\]) = tunnel\.ScopedDecisionCounts\(\)$', native)
        self.assertEqual(len(grouped), 1)
        decisions = re.findall(r'stats\["([a-zA-Z]+)"\]', grouped[0])
        self.assertEqual(decisions, ["scopedApplied", "scopedPlanExpired", "scopedApplyExpired", "scopedDeclined"])
        keys.extend(decisions)
        self.assertCountEqual(fields, keys)
        self.assertEqual(len(fields), len(set(fields)))
        # Pin both language surfaces to the independently enumerated Go test.
        expected_src = (ROOT / "mobile/mihomo/route_observation_counts_test.go").read_text()
        expected = expected_src.split("expected := []string{", 1)[1].split("}", 1)[0]
        self.assertCountEqual(fields, re.findall(r'"([a-zA-Z]+)"', expected))
        self.assertEqual(len(fields), 497)
        self.assertIn("sing_tun.AppendDNSRelayCounts(stats)", native)
        self.assertEqual({name for name in fields if name.startswith("dnsUdp")}, {
            "dnsUdpEntries", "dnsUdpStartupRejected", "dnsUdpStartupMicros", "dnsUdpQueuedMicros",
            "dnsUdpHandoffMicros", "dnsUdpAnswerMicros", "dnsUdpWriteMicros",
            "dnsUdpStale", "dnsUdpPhysicalReady", "dnsUdpDeadlines",
            "dnsUdpReceived", "dnsUdpWritten", "dnsUdpWriteError", "dnsUdpCancelled",
            "dnsUdpInvalid", "dnsUdpHandoffFailed", "dnsUdpServerFailure",
            "dnsUdpSlowHandoff", "dnsUdpSlowAnswer", "dnsUdpSlowWrite",
        })
        self.assertEqual({name for name in fields if name.startswith("tcpPostHello")}, {
            "tcpPostHelloPending", "tcpPostHelloWait", "tcpPostHelloPreferred",
        })
        self.assertEqual({name for name in fields if name.startswith("udpQUIC")}, {
            "udpQUICTrial", "udpQUICOpenReplies", "udpQUICFollowups",
        })
        self.assertEqual({name for name in fields if name.startswith("tcpDirect") and name.endswith("Blocked")}, {
            "tcpDirectLoopbackBlocked", "tcpDirectOtherAddressBlocked",
        })
        self.assertEqual({name for name in fields if name.startswith("underlay")}, {
            "underlayChanges", "underlayHeld", "underlayResumed", "underlayExpired", "underlayFull",
            "underlayCancelled", "underlayRefresh", "underlayPublished", "underlayFallback",
        })
        self.assertIn('sing_tun.AppendUnderlayCounts(stats)', native)
        background = {"tcpBackground" + field for field in (
            "Observed", "Busy", "Coverage", "Eligible", "Paused", "Limited", "Started", "DNSChecks", "DNSReady", "Attempts", "Verified",
            "Bytes", "Canceled", "Unconfirmed", "Paired", "Direct", "Proxy", "Deferred", "Supported")}
        self.assertEqual(background, {name for name in fields if name.startswith("tcpBackground")})
        sibling = {"tcpSibling" + arm + field for arm in ("Control", "Pilot")
                   for field in ("Idle", "Primary", "Standby", "Other", "Direct",
                                 "OverlapWrites", "OverlapBytes", "HandoffMicros")}
        self.assertEqual(sibling | {"tcpSiblingDeferred"}, {name for name in fields if name.startswith("tcpSibling")})
        expected_opening = {
            "tcpHelloOpening", "tcpHelloFollowup", "tcpInteractionHistory",
            "tcpHelloOverlapWrites", "tcpHelloOverlapBytes",
        }
        expected_opening.update("tcpHello" + role + outcome
                                for role in ("Primary", "Standby")
                                for outcome in ("Idle", "Cancelled", "Valid", "Failed", "Other"))
        self.assertTrue(expected_opening.issubset(fields))
        self.assertTrue({"tcpHelloIncomplete", "tcpHelloNonTLS", "tcpHelloUnsupported",
                         "tcpHelloTrailing", "tcpHelloReady", "udpQUICTrial",
                         "tcpHelloRecord", "tcpHelloVersion", "tcpHelloFragment",
                         "tcpHelloStructure", "tcpHelloExtension", "tcpHelloExtensionFormat",
                         "tcpHelloConflict", "tcpHelloKeyShare", "tcpHelloSuite",
                         "tcpHelloReadyExtended",
                         "tcpHelloRecordVersion", "tcpHelloLegacyVersion", "tcpHelloOfferedVersion",
                         "tcpHelloExtensionLow", "tcpHelloExtensionHigh",
                         "tcpHelloReadyMultiRecord", "tcpHelloReadyFragmentLimit", "tcpHelloReadyStatusList",
                         "tcpHelloPrivate", "tcpHelloEarlyData", "tcpHelloOversize",
                         "tcpRelayFatalAlert", "tcpPostHelloPending", "tcpPostHelloWait", "learningPostHelloClaimed", "tcpPostHelloPreferred",
                         "learningQUICRotatingClaimed", "learningQUICRecoveryClaimed", "learningPacedReplyClaimed",
                         "learningCoverageClaimed", "learningReusedSlotClaimed", "learningTimeoutReviewClaimed",
                         "learningRevisitQualified", "learningRevisitRanked",
                         "scopedSetupLease", "scopedSetupDNS", "scopedSetupPlan", "scopedAdmissionRefreshed",
                         "scopedRenewalNotified", "scopedRenewalTimeout", "scopedRenewalCanceled",
                         "learningQUICSamples", "learningQUICPeerChanges", "learningQUICPeerResumed",
                         "learningQUICBindingChanges", "learningQUICCompared", "learningQUICPaired"}.issubset(fields))
        for field in fields:
            self.assertRegex(field, r'^(?:learning|quiet|tcp|udp|ordinary|scoped|close|underlay|dnsUdp)[A-Z][a-zA-Z]+$')
        self.assertIn('val count = stats.optLong(name, -1L)', dump)
        host = (ROOT / "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/AndroidDnsHandoffTimings.kt").read_text()
        self.assertCountEqual(re.findall(r'"(dnsHost[A-Za-z]+)"', host),
                              ["dnsHost" + stage + "Micros" for stage in
                               ("Bootstrap", "Establish", "Commit", "Attach", "Load", "Select", "Listen", "Switch")])
        self.assertIn('AndroidDnsHandoffTimings.process.snapshot().forEach { (name, count) ->', dump)
        network = (ROOT / "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/AndroidNetworkLearning.kt").read_text()
        self.assertCountEqual(re.findall(r'"(learningHost[A-Za-z]+)"', network),
                              ["learningHost" + key for key in (
                                  "Ready", "ProofPresent", "ProofUnsupported", "ProofUnavailable", "ProofStable",
                                  "ProofChanged", "HandleChanged", "CapabilitiesChanged", "OtherChanged",
                                  "EnvironmentUnavailable", "EnvironmentCold", "EnvironmentMatch", "EnvironmentWeak",
                                  "BridgeFailures")] +
                              ["learningHost" + group + key for group in ("Wifi", "Cellular", "Other")
                               for key in ("Ready", "EnvironmentUnavailable", "EnvironmentCold",
                                           "EnvironmentMatch", "EnvironmentWeak")])
        self.assertIn('AndroidNetworkLearning.process.snapshot().forEach { (name, count) ->', dump)
        self.assertEqual(re.findall(r'writer\.[^\n]+', dump), ['writer.println("$name=$count")'] * 3)
        self.assertIn('appservice.AppendLearningCounts(stats)', native)
        self.assertIn('tunnel.AppendSelectionReviewCounts(stats)', native)


if __name__ == '__main__':
    unittest.main()
