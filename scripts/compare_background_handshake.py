#!/usr/bin/env python3
"""Compare anonymous routing-stats snapshots. Read no device or network data."""

from __future__ import annotations

import argparse
import json
from pathlib import Path

if __package__:
    from .routing_stats import counter_delta
else:
    from routing_stats import counter_delta

FIELDS = ("Observed", "Busy", "Coverage", "Eligible", "Paused", "Limited", "Started", "DNSChecks", "DNSReady", "Attempts", "Verified",
          "Bytes", "Canceled", "Unconfirmed", "Paired", "Direct", "Proxy", "Deferred", "Supported")
REQUIRED = {"tcpBackground" + key for key in FIELDS}


def compare(before: str, after: str) -> dict[str, int]:
    delta = counter_delta(before, after, REQUIRED)
    d = {key: delta["tcpBackground" + key] for key in FIELDS}
    # The device exports individual monotonic counters. A sample taken
    # during a comparison may split the launch and completion over two
    # windows. Never turn a partial pair into a win, failure or saved visit.
    if (d["Canceled"] + d["Unconfirmed"] + d["Paired"] != d["Started"] or
            not d["DNSReady"] <= d["DNSChecks"] <= d["Started"] or
            not 2 * d["Paired"] <= d["Verified"] <= d["Attempts"] <= 2 * d["Started"] or
            d["Direct"] + d["Proxy"] > d["Paired"] or
            d["Started"] + d["Paused"] > d["Eligible"] or
            d["Busy"] + d["Coverage"] + d["Eligible"] > d["Observed"] or
            d["Bytes"] > d["Attempts"] * (40 << 10) or d["Verified"] and not d["Bytes"]):
        raise ValueError("incomplete comparison window, sample again while idle")
    return {
        "observed_closes": d["Observed"],
        "skipped_for_unmeasured_members": d["Coverage"],
        "eligible_pairs": d["Eligible"],
        "busy": d["Busy"],
        "limited": d["Limited"],
        "paused": d["Paused"],
        "started": d["Started"],
        "mapped_dns_checks": d["DNSChecks"],
        "mapped_dns_usable": d["DNSReady"],
        "canceled": d["Canceled"],
        "unconfirmed": d["Unconfirmed"],
        "adapter_attempts": d["Attempts"],
        "verified_handshakes": d["Verified"],
        "additional_tls_bytes": d["Bytes"],
        "comparable_pairs": d["Paired"],
        "direct_clear_lead": d["Direct"],
        "proxy_clear_lead": d["Proxy"],
        "no_committed_lead": d["Paired"] - d["Direct"] - d["Proxy"],
        # A single hint can affect multiple plans, even after the snapshot
        # which recorded it. Neither field attests to application success.
        "trial_plans_deferred": d["Deferred"],
        "trial_reservations_supported": d["Supported"],
    }


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("before", type=Path)
    parser.add_argument("after", type=Path)
    args = parser.parse_args()
    try:
        data = compare(args.before.read_text(encoding="utf-8"), args.after.read_text(encoding="utf-8"))
    except (ValueError, OSError) as exc:
        parser.error(str(exc) if type(exc) is ValueError else "cannot read routing snapshots")
    print(json.dumps(data, indent=2))


if __name__ == "__main__":
    main()
