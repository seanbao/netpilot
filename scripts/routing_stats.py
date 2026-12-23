"""Read the requested anonymous integer counters from an existing VPN service dump."""

from __future__ import annotations

import re


def snapshot(text: str, required: set[str]) -> tuple[int, dict[str, int]]:
    pids = set()
    values: dict[str, int] = {}
    for line in text.splitlines():
        if match := re.search(r"(?:^|\s)pid=([0-9]{1,10})\b", line):
            pids.add(int(match.group(1)))
        name, _, raw = line.strip().partition("=")
        if name not in required:
            continue
        if name in values or not re.fullmatch(r"[0-9]{1,19}", raw) or int(raw) >= 1 << 63:
            raise ValueError("invalid or repeated routing counter")
        values[name] = int(raw)
    if len(pids) != 1 or 0 in pids:
        raise ValueError("expected one live VPN service process")
    if values.keys() != required:
        raise ValueError("incomplete routing counters")
    return pids.pop(), values


def counter_delta(before: str, after: str, required: set[str]) -> dict[str, int]:
    start_pid, start = snapshot(before, required)
    end_pid, end = snapshot(after, required)
    if start_pid != end_pid:
        raise ValueError("VPN service restarted during this measurement")
    delta = {key: end[key] - start[key] for key in required}
    if any(n < 0 for n in delta.values()):
        raise ValueError("counter reset or snapshots out of order")
    return delta
