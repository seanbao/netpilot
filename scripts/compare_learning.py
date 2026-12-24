#!/usr/bin/env python3
"""Compare two quiet NetPilot routing-stats dumps from one VPN process, offline."""

from __future__ import annotations

import argparse
import json
from pathlib import Path

if __package__:
    from .routing_stats import counter_delta, snapshot
else:
    from routing_stats import counter_delta, snapshot

VISITS = ("TCPVisits", "ColdVisits", "NoProofVisits", "RestoredVisits")
HISTORY = ("ExactLookups", "ExactHit", "SessionHit", "ShortHit", "ExactRanked",
           "RevisitRanked", "ShortRanked", "ExactAdopted", "SessionAdopted",
           "ShortAdopted", "HistoryExpired", "HistoryPaused", "HistorySaved", "HistoryWithdrawn")
COVERAGE = ("TCPClosed", "CloseFailed", "ShortClosed", "ShortEligible", "ShortNoProof",
            "ShortOneSided", "ShortInsufficient", "ShortPaired", "ShortTargets", "PairedTargets")
CHURN = ("TargetsAdded", "TargetsExpired", "TargetsEvicted", "TLSRaces", "TLSRepeated")
TRANSPORTS = ("Wifi", "Cellular", "Other")
ENVIRONMENT = ("EnvironmentUnavailable", "EnvironmentCold", "EnvironmentMatch", "EnvironmentWeak")
HOST = ("Ready", "ProofPresent", "ProofUnsupported", "ProofUnavailable", "ProofStable",
        "ProofChanged", "HandleChanged", "CapabilitiesChanged", "OtherChanged", "BridgeFailures") + ENVIRONMENT
WRITE_BUSY = ("WriteWorkerBusy", "WriteConnectionBusy", "WriteStateBusy", "WriteBudget")
WRITE_STALE = ("WriteViewChanged", "WriteBaseChanged", "WriteIneligible")
WRITE_OUTCOMES = ("WriteCommitted", "WriteNoop", "WriteBusy", "WriteStale", "WriteFailed")
WRITE_BINS = ("WriteWithinOne", "WriteWithinFive", "WriteWithinTwenty", "WriteOverTwenty")
WRITE_UPPER_MS = (1, 5, 20, None)
SHADOW = ("Eligible", "Exact", "Similar", "Paired", "Sibling", "Abstain", "Agree", "Disagree",
          "Observed", "Matched", "Fast", "Slow", "Failed", "Stored", "Withdrawn", "Strengthened",
          "Weak", "Medium", "Strong", "BelowFloor", "DisagreeClosed", "DisagreeMatched",
          "ReviewQueued", "ReviewShadow", "ReviewRank", "ReviewOther",
          "WriteAttempts", *WRITE_OUTCOMES, *WRITE_BUSY, *WRITE_STALE, "WriteMicros", *WRITE_BINS,
          "WriteRows", "WriteDroppedRows", "WriteVetoDropped", "RecoveryQueued", "RecoveryCommitted")
HISTOGRAMS = {"First": "first_down", "Exchange": "short_exchange", "Block": "first_64_KiB", "Payload": "first_512_KiB"}
BINS = ("WithinFifty", "WithinHundred", "WithinQuarter", "WithinHalf", "WithinSecond", "WithinThree", "Longer")
UPPER_MS = (50, 100, 250, 500, 1000, 3000, None)
TLS_GROUPS = {"Stream": "all", "Htwo": "offered_h2", "PSK": "offered_psk"}
TLS_PHASES = {"First": "first_down", "Block": "first_64_KiB", "Payload": "first_512_KiB", "LongWait": "long_stream_wait"}
TLS_SUFFIXES = {"Observed"} | {phase + unit for phase in TLS_PHASES for unit in ("", "Micros")}
EXTRA = ("HelloOverlapWrites", "HelloOverlapBytes", "PlainDialRaced", "BackgroundBytes")
LINK = (
    "Terminal", "Closed", "IOError", "OtherError", "PeerReset", "PeerStopIO", "PeerStopUnconfirmed",
    "PeerStopEOF", "Recovered", "RacePeerStop", "SerialPeerStop", "NoSensor", "Suppressed",
    "Correction", "TCP", "TCPSent", "TCPRetrans", "TCPWindow", "TCPCongested", "TCPRTTMicros",
    "TCPDeviationMicros", "TCPMinMicros", "QUIC", "QUICSent", "QUICLost", "QUICRTTMicros",
    "QUICDeviationMicros", "QUICMinMicros", "IPFour", "IPSix", "InnerUDP", "Direct", "Proxy",
    "Wifi", "Cellular", "Other", "Cold", "Reused", "Concurrent", "Shared", "ColdRTTMicros",
    "ReusedRTTMicros", "ConcurrentRTTMicros", "Pressure", "Eligible", "Abstain", "Common", "Fast",
    "Slow", "Confirmed", "Hit", "Miss", "Unresolved", "RaceHit", "Overturned", "Reordered",
)
ARMS = ("Idle", "Primary", "Standby", "Other", "Direct", "OverlapWrites", "OverlapBytes", "HandoffMicros")
LINK_REQUIRED = ({"learningTransport" + name for name in LINK}
                 | {"tcpTransport" + group + name for group in ("Pilot", "Control") for name in ARMS}
                 | {"tcpTransportDeferred"})
BASE_REQUIRED = (
    {"learning" + name for name in VISITS + HISTORY + COVERAGE + CHURN}
    | {"learningHost" + name for name in HOST}
    | {"learningHost" + group + name for group in TRANSPORTS for name in ("Ready", *ENVIRONMENT)}
    | {"learningShadow" + name for name in SHADOW}
    | {"learning" + phase + label for phase in HISTOGRAMS for label in BINS}
    | {"tcpTLS" + group + name for group in TLS_GROUPS for name in TLS_SUFFIXES}
    | {"tcpTLSPeerBound", "tcpTLSPeerBoundMicros"}
    | {"tcp" + name for name in EXTRA}
)
# The first transport-enabled build did not split late zero-byte writes.
# A complete old capture stays readable without synthesizing a zero count.
ORIGINAL_LINK_REQUIRED = BASE_REQUIRED | LINK_REQUIRED
WRITE_LINK_REQUIRED = ORIGINAL_LINK_REQUIRED | {"learningTransportStopAfterDown"}
REQUIRED = WRITE_LINK_REQUIRED | {"learningTransportPeerStopLate"}


def _ratio(numerator: int, denominator: int) -> float | None:
    if numerator > denominator:
        raise ValueError("inconsistent routing counts, sample again when quiet")
    return round(numerator / denominator, 6) if denominator else None


def _distribution(counts: list[int], upper_ms=UPPER_MS) -> dict:
    # Nearest-rank intervals. Nothing about the last bucket supplies an upper
    # bound and individual samples cannot be reconstructed from these counts.
    n = sum(counts)

    def interval(percent: int) -> dict | None:
        rank = (n * percent + 99) // 100
        lower = 0
        for count, upper in zip(counts, upper_ms):
            if 0 < rank <= count:
                return {"above": lower, "at_most": upper}
            rank -= count
            lower = upper
        return None

    return {"samples": n, "counts": counts, "p50_ms": interval(50), "p95_ms": interval(95)}


def _mean(values: dict[str, int], stem: str, *, samples: int | None = None) -> dict:
    n = values[stem] if samples is None else samples
    micros = values[stem + "Micros"]
    if micros and not n:
        raise ValueError("incomplete timing window, sample again when quiet")
    return {"samples": n, "total_us": micros, "mean_ms": round(micros / n / 1000, 3) if n else None}


def _shadow_writes(shadow: dict[str, int], end: dict[str, int]) -> tuple[dict, int]:
    # Starts and completions cross snapshot boundaries. A window can legitimately
    # finish more batches than it starts, and a pending write has no outcome yet.
    completed = sum(shadow[k] for k in WRITE_OUTCOMES)
    pending = end["learningShadowWriteAttempts"] - sum(end["learningShadow" + k] for k in WRITE_OUTCOMES)
    counts = [shadow[k] for k in WRITE_BINS]
    if (pending < 0 or pending + completed < shadow["WriteAttempts"]
            or sum(counts) != completed
            or sum(shadow[k] for k in WRITE_BUSY) != shadow["WriteBusy"]
            or sum(shadow[k] for k in WRITE_STALE) != shadow["WriteStale"]
            or not shadow["WriteVetoDropped"] <= shadow["WriteDroppedRows"] <= shadow["WriteRows"]):
        raise ValueError("inconsistent shadow write counts, sample again when quiet")
    timing = {**_distribution(counts, WRITE_UPPER_MS), "bucket_upper_ms": WRITE_UPPER_MS,
              **_mean(shadow, "Write", samples=completed)}
    return timing, pending


def _by_transport(delta: dict[str, int], host: dict[str, int]) -> dict:
    fields = ("Ready", *ENVIRONMENT)
    groups = {group.lower(): {k: delta["learningHost" + group + k] for k in fields}
              for group in TRANSPORTS}
    if (any(sum(row[k] for k in ENVIRONMENT) != row["Ready"] for row in groups.values())
            or any(sum(row[k] for row in groups.values()) != host[k] for k in fields)):
        raise ValueError("inconsistent transport publication counts, sample again when quiet")
    for row in groups.values():
        revisits = row["EnvironmentWeak"] + row["EnvironmentMatch"]
        row["ratios"] = {
            "unavailable_per_ready": _ratio(row["EnvironmentUnavailable"], row["Ready"]),
            "cold_per_ready": _ratio(row["EnvironmentCold"], row["Ready"]),
            "revisit_per_ready": _ratio(revisits, row["Ready"]),
            "weak_per_environment_revisit": _ratio(row["EnvironmentWeak"], revisits),
        }
    return groups


def _egress(link, delta, coverage):
    samples = link["TCP"] + link["QUIC"]
    ended = sum(link[name] for name in ("Closed", "IOError", "OtherError", "PeerReset",
                                        "PeerStopIO", "PeerStopUnconfirmed", "PeerStopEOF"))
    stops = link["PeerStopIO"] + link["PeerStopUnconfirmed"] + link["PeerStopEOF"]
    if (ended != link["Terminal"] or ended > coverage["TCPClosed"]
            or link.get("StopAfterDown", 0) > link["PeerStopIO"]
            or link.get("PeerStopLate", 0) + link["Recovered"] > link["PeerStopEOF"]
            or stops != link["RacePeerStop"] + link["SerialPeerStop"]
            or link["Recovered"] > min(link["PeerStopEOF"], coverage["CloseFailed"], coverage["ShortClosed"])
            or samples != link["Cold"] + link["Reused"] + link["Concurrent"]
            or samples != link["Wifi"] + link["Cellular"] + link["Other"]
            or samples != link["Direct"] + link["Proxy"] or samples != link["IPFour"] + link["IPSix"]
            or link["Shared"] > samples or link["Reused"] + link["Concurrent"] > link["Shared"]
            or link["InnerUDP"] > samples or link["Pressure"] > samples or link["TCPCongested"] > link["TCP"]
            or link["RaceHit"] > link["Hit"] or link["Abstain"] > link["Eligible"]):
        raise ValueError("inconsistent egress counters, sample again when quiet")
    timings = {}
    for kind in ("TCP", "QUIC", "Cold", "Reused", "Concurrent"):
        timings[kind] = {"rtt": _mean(link, kind + "RTT", samples=link[kind])}
        if kind in ("TCP", "QUIC"):
            timings[kind]["deviation"] = _mean(link, kind + "Deviation", samples=link[kind])
    trials = {}
    for arm in ("Control", "Pilot"):
        row = {field: delta["tcpTransport" + arm + field] for field in ARMS}
        handoffs = row["Idle"] + row["Primary"] + row["Standby"]
        if row["Direct"] > handoffs:
            raise ValueError("inconsistent opening results")
        trials[arm.lower()] = {"counts": row, "handoff": _mean(row, "Handoff", samples=handoffs)}
    return {"counts": link, "timings": timings, "opening_arms": trials,
            "opening_budget_deferred": delta["tcpTransportDeferred"],
            "prediction_accuracy_on_resolved": _ratio(link["Hit"], link["Hit"] + link["Miss"]),
            "valid_sensor_fraction": _ratio(samples, samples + link["NoSensor"] + link["Suppressed"]),
            "raw_close_errors_with_recovered_short": link["Recovered"]}


def compare(before: str, after: str) -> dict:
    # Older complete captures have no egress fields. Reject partial upgrades
    # and mixed-version pairs instead of filling in zero observations.
    has_link = any(line.strip().partition("=")[0] in LINK_REQUIRED
                   for source in (before, after) for line in source.splitlines())
    has_detail = any(line.strip().partition("=")[0] == "learningTransportStopAfterDown"
                     for source in (before, after) for line in source.splitlines())
    has_late = any(line.strip().partition("=")[0] == "learningTransportPeerStopLate"
                   for source in (before, after) for line in source.splitlines())
    required = (REQUIRED if has_late else WRITE_LINK_REQUIRED if has_detail
                else ORIGINAL_LINK_REQUIRED if has_link else BASE_REQUIRED)
    delta = counter_delta(before, after, required)
    _, end = snapshot(after, required)

    def section(fields, prefix="learning"):
        return {key: delta[prefix + key] for key in fields}

    visits = section(VISITS)
    history = section(HISTORY)
    coverage = section(COVERAGE)
    churn = section(CHURN)
    host = section(HOST, "learningHost")
    by_transport = _by_transport(delta, host)
    shadow = section(SHADOW, "learningShadow")
    write_timing, pending = _shadow_writes(shadow, end)
    extra = section(EXTRA, "tcp")
    link = section(LINK, "learningTransport") if has_link else {}
    if has_detail:
        link["StopAfterDown"] = delta["learningTransportStopAfterDown"]
    if has_late:
        link["PeerStopLate"] = delta["learningTransportPeerStopLate"]
    egress = _egress(link, delta, coverage) if has_link else None
    proposed = shadow["Agree"] + shadow["Disagree"]
    comparable = host["ProofStable"] + host["ProofChanged"]
    # Only check identities whose increments belong to the same publication.
    # A close, adoption or byte milestone can occur long after the opening.
    if (coverage["ShortOneSided"] + coverage["ShortInsufficient"] + coverage["ShortPaired"] != coverage["ShortEligible"]
            or coverage["ShortNoProof"] + coverage["ShortEligible"] > coverage["ShortClosed"]
            or coverage["ShortClosed"] + coverage["CloseFailed"] - link.get("Recovered", 0) > coverage["TCPClosed"]
            or history["ExactRanked"] > history["ExactHit"] or history["ExactLookups"] > visits["ColdVisits"]
            or history["ShortRanked"] > history["ShortHit"] or history["RevisitRanked"] > history["SessionHit"]
            or visits["ColdVisits"] > visits["TCPVisits"] or visits["RestoredVisits"] > visits["TCPVisits"]
            or host["ProofPresent"] + host["ProofUnsupported"] + host["ProofUnavailable"] != host["Ready"]
            or comparable > host["ProofPresent"]
            or host["HandleChanged"] + host["CapabilitiesChanged"] + host["OtherChanged"] != host["ProofChanged"]
            or shadow["Eligible"] != proposed + shadow["Abstain"]
            or proposed != sum(shadow[k] for k in ("Exact", "Similar", "Paired", "Sibling"))
            or proposed != shadow["Weak"] + shadow["Medium"] + shadow["Strong"]
            or shadow["BelowFloor"] > shadow["Abstain"]
            or shadow["DisagreeClosed"] > shadow["Observed"]
            or shadow["DisagreeMatched"] > min(shadow["Matched"], shadow["DisagreeClosed"])
            or shadow["DisagreeClosed"] - shadow["DisagreeMatched"] > shadow["Observed"] - shadow["Matched"]
            or shadow["Fast"] + shadow["Slow"] + shadow["Failed"] > shadow["Matched"]
            or bool(extra["HelloOverlapWrites"]) != bool(extra["HelloOverlapBytes"])
            or extra["HelloOverlapWrites"] > extra["HelloOverlapBytes"]):
        raise ValueError("inconsistent routing window, sample again when quiet")

    # Do not divide the number of newly paired targets by newly seen targets
    # in the interval. A target can qualify before the first snapshot and
    # collect its sixth sample after it. Use process totals for these ratios.
    # Disagreement, close, and later independent reviews can fall in three
    # different windows. Only strict, decisive reviews compare the same paths.
    decisive = end["learningShadowReviewShadow"] + end["learningShadowReviewRank"]
    if (end["learningShadowDisagreeClosed"] > end["learningShadowDisagree"]
            or end["learningShadowReviewQueued"] > end["learningShadowDisagreeClosed"]
            or decisive + end["learningShadowReviewOther"] > end["learningShadowReviewQueued"]):
        raise ValueError("inconsistent shadow review totals, sample again when quiet")
    cumulative = {
        "shadow_write_in_flight": pending,
        "shadow_recovery_committed_per_queued": _ratio(end["learningShadowRecoveryCommitted"],
                                                       end["learningShadowRecoveryQueued"]),
        "shadow_decisive_reviews": decisive,
        "shadow_share_of_decisive_reviews": _ratio(end["learningShadowReviewShadow"], decisive),
        "paired_target_fraction": _ratio(end["learningPairedTargets"], end["learningShortTargets"]),
        "exact_adoption_per_ranked": _ratio(end["learningExactAdopted"], end["learningExactRanked"]),
        "session_adoption_per_ranked": _ratio(end["learningSessionAdopted"], end["learningRevisitRanked"]),
        "short_adoption_per_ranked": _ratio(end["learningShortAdopted"], end["learningShortRanked"]),
    }
    timing = {label: _distribution([delta["learning" + phase + name] for name in BINS])
              for phase, label in HISTOGRAMS.items()}
    tls = {}
    for group, label in TLS_GROUPS.items():
        prefix = "tcpTLS" + group
        tls[label] = {"observed": delta[prefix + "Observed"],
                      **{name: _mean(delta, prefix + phase) for phase, name in TLS_PHASES.items()}}
    return {
        "window": {
            "visits": visits, "history": history, "coverage": coverage, "churn": churn,
            "network_publications": host, "network_publications_by_transport": by_transport,
            "shadow": shadow, "shadow_write_timing": write_timing, "extra_work": extra,
            "egress": egress,
            "ratios": {
                "no_proof_per_visit": _ratio(visits["NoProofVisits"], visits["TCPVisits"]),
                "passive_restored_per_visit": _ratio(visits["RestoredVisits"], visits["TCPVisits"]),
                "exact_hit_per_lookup": _ratio(history["ExactHit"], history["ExactLookups"]),
                "exact_ranked_per_cold_visit": _ratio(history["ExactRanked"], visits["ColdVisits"]),
                "paired_per_eligible_short_close": _ratio(coverage["ShortPaired"], coverage["ShortEligible"]),
                "failed_per_close": _ratio(coverage["CloseFailed"], coverage["TCPClosed"]),
                "repeat_per_observed_race": _ratio(churn["TLSRepeated"], churn["TLSRaces"]),
                "eviction_per_removal": _ratio(churn["TargetsEvicted"], churn["TargetsExpired"] + churn["TargetsEvicted"]),
                "proof_present_per_ready": _ratio(host["ProofPresent"], host["Ready"]),
                "proof_changed_per_comparable": _ratio(host["ProofChanged"], comparable),
                "weak_per_environment_revisit": _ratio(host["EnvironmentWeak"], host["EnvironmentWeak"] + host["EnvironmentMatch"]),
                "shadow_write_committed_per_completed": _ratio(shadow["WriteCommitted"], write_timing["samples"]),
                "shadow_write_dropped_per_row": _ratio(shadow["WriteDroppedRows"], shadow["WriteRows"]),
                "shadow_proposal_per_eligible": _ratio(proposed, shadow["Eligible"]),
                "shadow_below_floor_per_abstention": _ratio(shadow["BelowFloor"], shadow["Abstain"]),
                "shadow_disagreement_match_per_closed": _ratio(shadow["DisagreeMatched"], shadow["DisagreeClosed"]),
                "shadow_agreement_per_proposal": _ratio(shadow["Agree"], proposed),
                "shadow_carrier_match_per_observed": _ratio(shadow["Matched"], shadow["Observed"]),
            },
            "bucket_upper_ms": UPPER_MS, "qualified_timing": timing, "tls": tls,
            "peer_wait_lower_bound": _mean(delta, "tcpTLSPeerBound"),
        },
        "process_through_end": cumulative,
        "notes": [
            "Ratios are fractions. Null means no denominator or no finite upper bound.",
            "Coverage counts active target occurrences. A restart or eviction can start another occurrence.",
            "H2 and PSK offers may overlap. Stream waits include scheduling and can span different requests.",
            "Network groups count Ready publications. Other includes Ethernet.",
            "Write timing and commit share use batches completed in the window. Pending writes can span windows.",
            "WriteBusy, WriteStale and WriteFailed count discarded batches. WriteVetoDropped counts discarded withdrawals.",
            "Recovery counts targets. The cumulative share uses recovered commits and queued first wins in this process.",
            "Reviews can span windows. The process share uses only decisive strict-network comparisons and excludes ReviewOther.",
            "Only actual carriers are observed. Neither shadow agreement nor a cancelled peer proves time saved.",
            "Egress RTT measures the outer peer. QUIC lost packets can be corrected. TCP retransmissions are separate.",
            "A qualified peer EOF can overlap a raw Close error. Recovered is that exact intersection.",
            "Opening arms measure TLS handoffs, excluding unclassified attempts. Resolved forecasts require a later short exchange.",
        ],
    }


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("before", type=Path)
    parser.add_argument("after", type=Path)
    args = parser.parse_args()
    try:
        report = compare(args.before.read_text(encoding="utf-8"), args.after.read_text(encoding="utf-8"))
    except (OSError, ValueError) as exc:
        parser.error(str(exc) if type(exc) is ValueError else "cannot read routing snapshots")
    print(json.dumps(report, indent=2))


if __name__ == "__main__":
    main()
