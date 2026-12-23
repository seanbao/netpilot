import json
from pathlib import Path
import re
import unittest

from scripts.compare_sibling_timing import REQUIRED, compare, parse_snapshot


def snapshot(pid=10, **fields):
    return "\n".join([f"SERVICE NetpilotVpnService pid={pid}", "target=private.invalid"] + [
        f"  {name}={17 + fields.get(name.removeprefix('tcpSibling'), 0)}" for name in sorted(REQUIRED)
    ])


class TimingSummaryTest(unittest.TestCase):
    def test_matches_android(self):
        service = Path(__file__).resolve().parents[2] / "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/NetpilotVpnService.kt"
        self.assertEqual(REQUIRED, set(re.findall(r'"(tcpSibling[A-Za-z]+)"', service.read_text())))

    def test_only_known_handoffs_have_a_mean(self):
        start = snapshot()
        finish = snapshot(ControlIdle=3, ControlOther=2, ControlStandby=2, ControlPrimary=1,
                          ControlDirect=4, ControlHandoffMicros=189000, ControlOverlapBytes=5100,
                          ControlOverlapWrites=4, PilotOther=1, Deferred=5)
        d = compare(start, finish)
        self.assertEqual(d["deferred"], 5)
        self.assertEqual(d["control"]["observations"], 8)
        self.assertEqual(d["control"]["overlapping_handoffs"], 3)
        self.assertEqual(d["control"]["mean_known_handoff_ms"], 31.5)
        self.assertEqual(d["control"]["known_proxy_handoffs"], 2)
        self.assertEqual(d["control"]["additional_hello_bytes"], 5100)
        self.assertIsNone(d["pilot"]["mean_known_handoff_ms"])
        self.assertNotIn("private", json.dumps(d))
        self.assertNotIn("pid", json.dumps(d))

    def test_rejects_missing_or_repeated_counters_without_echoing_values(self):
        for text in (snapshot().split("\n", 1)[1], snapshot().rsplit("\n", 1)[0],
                     snapshot() + "\ntcpSiblingPilotPrimary=1",
                     snapshot().replace("tcpSiblingControlDirect=17", "tcpSiblingControlDirect=private.invalid")):
            with self.assertRaises(ValueError) as error:
                parse_snapshot(text)
            self.assertNotIn("private", str(error.exception))

    def test_rejects_restarts_resets_and_impossible_deltas(self):
        for finish in (snapshot(pid=2), snapshot(ControlOther=-1), snapshot(PilotDirect=1),
                       snapshot(PilotPrimary=1), snapshot(PilotOverlapBytes=500),
                       snapshot(PilotOverlapBytes=4096, PilotOverlapWrites=2)):
            with self.assertRaises(ValueError):
                compare(snapshot(), finish)
