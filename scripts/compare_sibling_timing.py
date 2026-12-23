#!/usr/bin/env python3
"""Compare two explicit NetPilot routing-stats snapshots without collecting traffic."""

from __future__ import annotations

import argparse
import json
from pathlib import Path

if __package__:
    from .routing_stats import counter_delta, snapshot
else:
    from routing_stats import counter_delta, snapshot


ARMS = ("Control", "Pilot")
FIELDS = ("Primary", "Standby", "Idle", "Other", "Direct",
          "HandoffMicros", "OverlapBytes", "OverlapWrites")
REQUIRED = {"tcpSibling" + arm + key for arm in ARMS for key in FIELDS}
REQUIRED.add("tcpSiblingDeferred")


def parse_snapshot(text: str) -> tuple[int, dict[str, int]]:
    return snapshot(text, REQUIRED)


def compare(before: str, after: str) -> dict:
    delta = counter_delta(before, after, REQUIRED)

    result = {"deferred": delta["tcpSiblingDeferred"]}
    for arm in ARMS:
        fields = {k: delta["tcpSibling" + arm + k] for k in FIELDS}
        compared = fields["Primary"] + fields["Standby"]
        delivered = compared + fields["Idle"]
        total = delivered + fields["Other"]
        # The platform reads separate monotonic counters. At a busy boundary
        # a count and its cost may span snapshots. Reject impossible windows.
        if (fields["Direct"] > delivered or
                (fields["HandoffMicros"] > 0) != (delivered > 0) or
                (fields["OverlapBytes"] > 0) != (fields["OverlapWrites"] > 0) or
                fields["OverlapWrites"] < compared or
                fields["OverlapWrites"] > compared + 2 * fields["Other"]):
            raise ValueError("inconsistent handoff window, sample again when quiet")
        result[arm.lower()] = {
            "observations": total,
            "overlapping_handoffs": compared,
            "primary_handoffs": fields["Primary"],
            "standby_handoffs": fields["Standby"],
            "standby_never_started": fields["Idle"],
            "other_or_unknown": fields["Other"],
            "known_direct_handoffs": fields["Direct"],
            "known_proxy_handoffs": delivered - fields["Direct"],
            "mean_known_handoff_ms": round(fields["HandoffMicros"] / delivered / 1000, 3) if delivered else None,
            "additional_hello_writes": fields["OverlapWrites"],
            "additional_hello_bytes": fields["OverlapBytes"],
        }
    return result


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("before", type=Path)
    parser.add_argument("after", type=Path)
    args = parser.parse_args()
    try:
        report = compare(args.before.read_text(encoding="utf-8"), args.after.read_text(encoding="utf-8"))
    except (ValueError, OSError) as exc:
        parser.error(str(exc) if type(exc) is ValueError else "cannot read routing snapshots")
    print(json.dumps(report, indent=2))


if __name__ == "__main__":
    main()
