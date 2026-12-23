import json
from pathlib import Path
import re
import unittest

from scripts.compare_background_handshake import REQUIRED, compare


def snapshot(pid=42, **values):
    return "\n".join([f"SERVICE NetpilotVpnService pid={pid}", "Target=private.invalid"] + [
        f"  {field}={100 + values.get(field.removeprefix('tcpBackground'), 0)}"
        for field in sorted(REQUIRED)
    ])


class BackgroundHandshakeTest(unittest.TestCase):
    def test_closed_vocabulary_and_no_endpoint_echo(self):
        service = Path(__file__).resolve().parents[2] / "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/NetpilotVpnService.kt"
        self.assertEqual(set(re.findall(r'"(tcpBackground[A-Za-z]+)"', service.read_text())), REQUIRED)
        observed = compare(snapshot(), snapshot(Observed=8, Busy=2, Limited=1, Eligible=5, Paused=1,
                                               Started=4, Attempts=7, Verified=6, Paired=3, Direct=1, Proxy=1,
                                               Canceled=1, Bytes=20800, Deferred=9, Supported=1))
        self.assertEqual(observed["no_committed_lead"], 1)
        self.assertEqual(observed["trial_plans_deferred"], 9)
        self.assertEqual(observed["additional_tls_bytes"], 20800)
        self.assertNotIn("private", json.dumps(observed))
        self.assertNotIn("pid", json.dumps(observed))

    def test_reject_resets_restarts_partial_pairs_and_unknown_data(self):
        for last in (snapshot(pid=8), snapshot(Observed=-1), snapshot(Started=1),
                     snapshot(Verified=1), snapshot(Direct=1), snapshot(Attempts=1),
                     snapshot(Observed=1, Eligible=1, Started=1, Paired=1, Attempts=2, Verified=2, Bytes=81921),
                     snapshot(Observed=1, Eligible=1, Started=1, Paired=1, Attempts=2, Verified=2, Bytes=0),
                     snapshot() + "\ntcpBackgroundBytes=123", snapshot().rsplit("\n", 1)[0],
                     snapshot().replace("tcpBackgroundBytes=100", "tcpBackgroundBytes=private.invalid"),
                     snapshot().replace("tcpBackgroundBytes=100", "tcpBackgroundBytes=9223372036854775808")):
            with self.assertRaises(ValueError) as error:
                compare(snapshot(), last)
            self.assertNotIn("private", str(error.exception))

    def test_expired_pair_and_usage_are_independent_across_windows(self):
        observed = compare(snapshot(), snapshot(Deferred=3, Supported=1))
        self.assertEqual(observed["trial_plans_deferred"], 3)
        self.assertEqual(observed["comparable_pairs"], 0)
        self.assertEqual(observed["trial_reservations_supported"], 1)

    def test_unmeasured_members_consume_no_dns_or_handshake_budget(self):
        result = compare(snapshot(), snapshot(Observed=2, Busy=1, Coverage=1))
        self.assertEqual(result["skipped_for_unmeasured_members"], 1)
        self.assertEqual(result["started"], 0)
        self.assertEqual(result["mapped_dns_checks"], 0)
        with self.assertRaises(ValueError):
            compare(snapshot(), snapshot(Observed=1, Coverage=1, Eligible=1))
