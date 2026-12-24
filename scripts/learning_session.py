#!/usr/bin/env python3
"""Generate a private Android shell sampler and compare its anonymous snapshots offline."""

from __future__ import annotations

import argparse
from collections import Counter
from datetime import datetime, timezone
import json
from pathlib import Path
import re

if __package__:
    from .compare_learning import BASE_REQUIRED, ORIGINAL_LINK_REQUIRED, REQUIRED, WRITE_LINK_REQUIRED, compare
    from .routing_stats import snapshot
else:
    from compare_learning import BASE_REQUIRED, ORIGINAL_LINK_REQUIRED, REQUIRED, WRITE_LINK_REQUIRED, compare
    from routing_stats import snapshot


DURATION = 48 * 60 * 60
INTERVAL = 15 * 60
IDENT = r"[A-Za-z_][A-Za-z0-9_]*"
COMPONENT = re.compile(rf"{IDENT}(?:\.{IDENT})+/\.?{IDENT}(?:\.{IDENT})*")
FAILURES = {"dump_failed", "unavailable", "ambiguous_pid", "incomplete", "invalid"}

# Keep raw dumps in the pipe. Only a complete set of unique unsigned counters
# from one process, or a fixed failure label, is allowed out of the filter.
_DEVICE = r"""#!/system/bin/sh
set -efu
umask 077
export LC_ALL=C
cd "$(dirname "$0")"
trap '' HUP
# Atomic single-use directory. A second launch must never overwrite a session.
mkdir data || exit 1
interval=@INTERVAL@
duration=@DURATION@

filter_dump() {
    pid='' fields='' seen='|' count=0 failure='' complete=0
    while read -r line; do
        case "$line" in
            __netpilot_dump_finished__) complete=1; continue ;;
        esac
        for item in $line; do
            case "$item" in
                pid=*)
                    value=${item#pid=}
                    case "$value" in
                        ''|0*|*[!0-9]*|???????????*) failure=invalid ;;
                        *) if [ -n "$pid" ] && [ "$pid" != "$value" ]; then
                               failure=ambiguous_pid
                           fi
                           pid=$value ;;
                    esac ;;
            esac
        done
        name=${line%%=*}
        case "$name" in
            @FIELDS@) ;;
            *) continue ;;
        esac
        value=${line#*=}
        case "$seen" in *"|$name|"*) failure=invalid; continue ;; esac
        case "$value" in ''|*[!0-9]*|????????????????????*) failure=invalid; continue ;; esac
        if [ "${#value}" -eq 19 ] && [ "$value" \> 9223372036854775807 ]; then
            failure=invalid
            continue
        fi
        seen="$seen$name|"
        fields="$fields$name=$value
"
        count=$((count + 1))
    done
    if [ "$complete" != 1 ]; then failure=dump_failed
    elif [ -n "$failure" ]; then :
    elif [ -z "$pid" ]; then failure=unavailable
    elif [ "$count" -ne @COUNT@ ]; then failure=incomplete
    fi
    if [ -n "$failure" ]; then
        printf 'status=%s\n' "$failure"
    else
        printf 'status=ok\npid=%s\n%s' "$pid" "$fields"
    fi
}

publish_plan() {
    printf 'started=%s\nduration=%s\ninterval=%s\n' "$start" "$duration" "$interval" > data/.plan
    mv data/.plan data/session.txt
}

finish() {
    # A STOP or signal before the first dump still has a readable plan.
    if [ ! -f data/session.txt ]; then publish_plan; fi
    printf 'status=%s\nended=%s\n' "$1" "$(date +%s)" > data/.end
    mv data/.end data/finished.txt
    exit 0
}

# Use the first actual snapshot's clock for both timestamps. Publishing
# the plan before the dump can cross a second boundary or a long suspend.
start=$(date +%s)
trap 'finish interrupted' INT TERM
deadline=$((start + duration))
due=$start
last=$start
index=0
while :; do
    if [ "$index" -eq 0 ]; then now=$start; else now=$(date +%s); fi
    if [ -f STOP ]; then finish stopped; fi
    if [ "$now" -lt "$last" ]; then finish clock_changed; fi
    last=$now
    if [ "$now" -gt "$deadline" ]; then finish completed; fi
    if [ "$now" -lt "$due" ]; then
        pause=$((due - now))
        if [ "$pause" -gt 30 ]; then pause=30; fi
        sleep "$pause"
        continue
    fi
    index=$((index + 1))
    printf 'time=%s\n' "$now" > data/.sample
    { dumpsys activity service '@COMPONENT@' routing-stats 2>/dev/null &&
      printf '\n__netpilot_dump_finished__\n'; } | filter_dump >> data/.sample
    if [ "$index" -eq 1 ]; then publish_plan; fi
    mv data/.sample "$(printf 'data/%06d.txt' "$index")"
    if [ "$now" -eq "$deadline" ]; then finish completed; fi
    # Keep the original wall-clock schedule across suspend. Never replay missed slots.
    due=$((start + ((now - start) / interval + 1) * interval))
    if [ "$due" -gt "$deadline" ]; then due=$deadline; fi
done
"""


def device_script(component: str, duration: int = DURATION, interval: int = INTERVAL) -> str:
    if not COMPONENT.fullmatch(component):
        raise ValueError("expected an Android package/service component")
    if not 1 <= duration <= DURATION or not 1 <= interval <= DURATION:
        raise ValueError("duration and interval must be positive seconds up to 48 hours")
    keys = sorted(REQUIRED)
    fields = "|\\\n            ".join("|".join(keys[i:i+3]) for i in range(0, len(keys), 3))
    return (_DEVICE.replace("@FIELDS@", fields).replace("@COUNT@", str(len(keys)))
            .replace("@COMPONENT@", component).replace("@DURATION@", str(duration))
            .replace("@INTERVAL@", str(interval)))


def _utc(epoch: int) -> str:
    return datetime.fromtimestamp(epoch, timezone.utc).isoformat().replace("+00:00", "Z")


def _read(path: Path) -> dict[str, str]:
    if path.is_symlink() or not path.is_file() or path.stat().st_size > 65536:
        raise ValueError("invalid session file")
    fields = {}
    for line in path.read_text(encoding="ascii").splitlines():
        key, sep, value = line.partition("=")
        if not sep or key in fields:
            raise ValueError("invalid session fields")
        fields[key] = value
    return fields


def _number(fields: dict[str, str], key: str) -> int:
    if not re.fullmatch(r"[1-9][0-9]{0,9}", fields.get(key, "")):
        raise ValueError("invalid session timing")
    return int(fields[key])


def _sample(path: Path):
    fields = _read(path)
    at = _number(fields, "time")
    status = fields.get("status")
    if status in FAILURES and fields.keys() == {"time", "status"}:
        return at, status, None, ""
    required = fields.keys() - {"time", "status", "pid"}
    if status != "ok" or required not in (REQUIRED, WRITE_LINK_REQUIRED, ORIGINAL_LINK_REQUIRED, BASE_REQUIRED):
        raise ValueError("invalid session sample")
    text = "\n".join(f"{k}={v}" for k, v in fields.items())
    pid, _ = snapshot(text, required)
    return at, status, pid, text


def report(directory: Path) -> dict:
    plan = _read(directory / "session.txt")
    start = _number(plan, "started")
    duration, interval = _number(plan, "duration"), _number(plan, "interval")
    if plan.keys() != {"started", "duration", "interval"} or max(duration, interval) > DURATION:
        raise ValueError("invalid session plan")
    deadline = start + duration
    status, end = "unfinished", None
    if (directory / "finished.txt").exists():
        final = _read(directory / "finished.txt")
        status, end = final.get("status"), _number(final, "ended")
        if (final.keys() != {"status", "ended"} or status not in {"completed", "stopped", "interrupted", "clock_changed"}
                or status == "completed" and end < deadline):
            raise ValueError("invalid session completion")
    counts = Counter()
    gaps, segments = [], []
    previous = first = None
    last = start
    prior_index = 0

    def gap(begin, finish, reason):
        if gaps and gaps[-1]["reason"] == reason and gaps[-1]["to_utc"] == _utc(begin):
            gaps[-1]["to_utc"] = _utc(finish)
        else:
            gaps.append({"from_utc": _utc(begin), "to_utc": _utc(finish), "reason": reason})

    def close_segment():
        if first and previous and first[0] < previous[0]:
            segments.append({"from_utc": _utc(first[0]), "to_utc": _utc(previous[0]),
                             "duration_seconds": previous[0] - first[0],
                             "comparison": compare(first[3], previous[3])})

    for path in sorted(directory.iterdir()):
        if not re.fullmatch(r"[0-9]{6}\.txt", path.name):
            continue
        index = int(path.stem)
        current = _sample(path)
        at, state, pid, text = current
        if at < last or at > deadline or previous and at == last:
            raise ValueError("out-of-order session timestamps")
        counts[state] += 1
        reason = None
        if index != prior_index + 1:
            reason = "missing_sample"
        elif previous is None:
            if at > start:
                reason = "late_start"
        elif state != "ok" or previous[1] != "ok":
            reason = state if state != "ok" else previous[1]
        elif ((at - start) // interval > (last - start) // interval + 1
              or at - last > interval + max(1, interval // 5)):
            reason = "sampling_gap"
        elif pid != previous[2]:
            reason = "service_restarted"
        else:
            # Check every adjacent pair. A mid-session reset could be invisible
            # if we compared only the first and last totals.
            try:
                compare(previous[3], text)
            except ValueError:
                reason = "reset_or_inconsistent_counts"
        if reason:
            close_segment()
            gap(last, at, reason)
            first = None
        if first is None and state == "ok":
            first = current
        previous, prior_index, last = current, index, at
    close_segment()
    if end and end < last and status != "clock_changed":
        raise ValueError("invalid session end time")
    if end and min(end, deadline) > last:
        gap(last, min(end, deadline), "no_final_sample")
    valid = sum(segment["duration_seconds"] for segment in segments)
    return {
        "started_utc": _utc(start), "planned_end_utc": _utc(deadline),
        "ended_utc": _utc(end) if end else None, "status": status, "completed": status == "completed",
        "planned_duration_seconds": duration, "interval_seconds": interval,
        "last_sample_utc": _utc(last) if previous else None, "sample_counts": dict(counts),
        "valid_duration_seconds": valid, "coverage_complete": status == "completed" and valid == duration,
        "gaps": gaps, "segments": segments,
    }


def main() -> None:
    parser = argparse.ArgumentParser(description=__doc__)
    commands = parser.add_subparsers(dest="command", required=True)
    make = commands.add_parser("make-device-script", help="generate a single-use sampler for Android shell")
    make.add_argument("--component", required=True)
    make.add_argument("--output", type=Path, required=True)
    make.add_argument("--duration-seconds", type=int, default=DURATION)
    make.add_argument("--interval-seconds", type=int, default=INTERVAL)
    read = commands.add_parser("report", help="compare continuous windows in the pulled data directory")
    read.add_argument("directory", type=Path)
    args = parser.parse_args()
    try:
        if args.command == "make-device-script":
            script = device_script(args.component, args.duration_seconds, args.interval_seconds)
            args.output.write_text(script, encoding="ascii")
        else:
            print(json.dumps(report(args.directory), indent=2))
    except (ValueError, OSError) as exc:
        parser.error(str(exc) if type(exc) is ValueError else "cannot read or write session files")


if __name__ == "__main__":
    main()
