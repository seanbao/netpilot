#!/usr/bin/env python3
"""Verify the bounded NetpilotVpnService framework start queue.

The verifier is host-only and read-only. It consumes a previously captured
``dumpsys activity services app.netpilot.android`` snapshot and never invokes
adb or mutates the device.
"""

from __future__ import annotations

import argparse
from dataclasses import dataclass
from pathlib import Path
import re
import sys


SCHEMA = "netpilot.android-service-start-queue.v1"
PACKAGE_NAME = "app.netpilot.android"
SERVICE_COMPONENT = f"{PACKAGE_NAME}/.NetpilotVpnService"
NORMALIZED_SERVICE_COMPONENT = (
    f"{PACKAGE_NAME}/{PACKAGE_NAME}.NetpilotVpnService"
)
START_REDELIVER_INTENT = 3
START_NOT_STICKY = 2
START_STICKY = 1
DURABLE_ACTION_KINDS = {
    f"{PACKAGE_NAME}.action.DISPATCH_DURABLE_NATIVE_EFFECT": "durable_dispatch",
    f"{PACKAGE_NAME}.action.RECOVER_DURABLE_NATIVE_AUTHORITY": "durable_recovery",
}

SERVICE_RECORD_HEADER = re.compile(
    r"(?m)^\s*\*\s+ServiceRecord\{(?P<header>[^\n]*)\}\s*$"
)
SERVICE_RECORD_COMPONENT = re.compile(
    r"(?:^|\s)u[0-9]+\s+"
    r"(?P<component>[A-Za-z0-9_.]+/[A-Za-z0-9_.$]+)"
    r"(?=\s|$)"
)
START_COMMAND_RESULT = re.compile(
    r"(?m)^\s*startCommandResult=(?P<value>\S+)\s*$"
)
LEGACY_START_STATE = re.compile(
    r"(?m)^\s*startRequested=(?P<start_requested>true|false)\s+"
    r"delayedStop=(?P<delayed_stop>true|false)\s+"
    r"stopIfKilled=(?P<stop_if_killed>true|false)\s+"
    r"callStart=(?P<call_start>true|false)\s+"
    r"lastStartId=(?P<last_start_id>[1-9][0-9]*)\s*$"
)
DELIVERED_STARTS_HEADER = re.compile(r"^\s*Delivered Starts:\s*$")
DELIVERED_START_HEADER = re.compile(
    r"(?m)^\s*#(?P<index>0|[1-9][0-9]*)\s+"
    r"id=(?P<start_id>[1-9][0-9]*)\b(?P<tail>[^\n]*)$"
)
ANY_DELIVERED_START_HEADER = re.compile(r"(?m)^\s*#")
DELIVERY_COUNT = re.compile(r"(?:^|\s)dxc=([1-9][0-9]*)(?=\s|$)")
INTENT_LINE = re.compile(
    r"(?m)^\s*intent=Intent\s*\{(?P<body>[^\n]*)\}\s*$"
)


class ServiceStartQueueError(RuntimeError):
    """Raised when a Service snapshot cannot prove the required start queue."""


@dataclass(frozen=True)
class DeliveredStart:
    index: int
    start_id: int
    delivery_count: int
    action: str
    action_kind: str


@dataclass(frozen=True)
class ServiceStartQueue:
    start_command_result: int
    delivered_starts: tuple[DeliveredStart, ...]


def _normalize_component(component: str, label: str) -> str:
    if component.count("/") != 1:
        raise ServiceStartQueueError(
            f"{label} component is malformed: {component!r}"
        )
    package_name, class_name = component.split("/", 1)
    if not package_name or not class_name:
        raise ServiceStartQueueError(
            f"{label} component is malformed: {component!r}"
        )
    if class_name.startswith("."):
        full_class_name = package_name + class_name
    elif class_name.startswith(package_name + "."):
        full_class_name = class_name
    else:
        raise ServiceStartQueueError(
            f"{label} component is not package-qualified: {component!r}"
        )
    return f"{package_name}/{full_class_name}"


def _target_service_block(snapshot: str) -> str:
    headers = list(SERVICE_RECORD_HEADER.finditer(snapshot))
    candidates: list[str] = []
    malformed_target_headers: list[str] = []
    for position, header_match in enumerate(headers):
        header = header_match.group("header")
        component_match = SERVICE_RECORD_COMPONENT.search(header)
        if component_match is None:
            if PACKAGE_NAME in header and "NetpilotVpnService" in header:
                malformed_target_headers.append(header.strip())
            continue
        component = component_match.group("component")
        try:
            normalized = _normalize_component(component, "ServiceRecord")
        except ServiceStartQueueError:
            if PACKAGE_NAME in component and "NetpilotVpnService" in component:
                malformed_target_headers.append(header.strip())
            continue
        if normalized != NORMALIZED_SERVICE_COMPONENT:
            continue
        block_end = (
            headers[position + 1].start()
            if position + 1 < len(headers)
            else len(snapshot)
        )
        candidates.append(snapshot[header_match.start() : block_end])

    if malformed_target_headers:
        raise ServiceStartQueueError(
            "target NetpilotVpnService ServiceRecord component is malformed"
        )
    if len(candidates) != 1:
        raise ServiceStartQueueError(
            "expected exactly one "
            f"{SERVICE_COMPONENT} ServiceRecord, found {len(candidates)}"
        )
    return candidates[0]


def _one_start_command_result(
    service_block: str,
    *,
    api_level: int,
    delivered_starts: tuple[DeliveredStart, ...],
) -> int:
    matches = START_COMMAND_RESULT.findall(service_block)
    if len(matches) == 1:
        raw_result = matches[0]
    elif len(matches) == 0 and api_level == 29:
        legacy = list(LEGACY_START_STATE.finditer(service_block))
        if len(legacy) != 1:
            raise ServiceStartQueueError(
                "API 29 requires exactly one complete legacy Service start state, "
                f"found {len(legacy)}"
            )
        state = legacy[0].groupdict()
        if (
            state["start_requested"] != "true"
            or state["delayed_stop"] != "false"
            or state["call_start"] != "true"
        ):
            raise ServiceStartQueueError(
                "API 29 legacy Service start state is not an active completed start"
            )
        if delivered_starts:
            return START_REDELIVER_INTENT
        return (
            START_NOT_STICKY
            if state["stop_if_killed"] == "true"
            else START_STICKY
        )
    else:
        raise ServiceStartQueueError(
            "expected exactly one parseable startCommandResult in "
            f"{SERVICE_COMPONENT}, found {len(matches)}"
        )
    if re.fullmatch(r"0|[1-9][0-9]*", raw_result) is None:
        raise ServiceStartQueueError(
            f"startCommandResult is malformed: {raw_result!r}"
        )
    result = int(raw_result)
    if result not in (0, 1, 2, START_REDELIVER_INTENT):
        raise ServiceStartQueueError(
            f"startCommandResult is not a known Service return mode: {result}"
        )
    return result


def _delivered_section(service_block: str) -> str | None:
    lines = service_block.splitlines()
    header_indexes = [
        index
        for index, line in enumerate(lines)
        if DELIVERED_STARTS_HEADER.fullmatch(line)
    ]
    if len(header_indexes) > 1:
        raise ServiceStartQueueError(
            "NetpilotVpnService contains duplicate Delivered Starts sections"
        )
    if not header_indexes:
        if any("Delivered Start" in line for line in lines):
            raise ServiceStartQueueError(
                "NetpilotVpnService Delivered Starts header is malformed"
            )
        return None

    header_index = header_indexes[0]
    header_line = lines[header_index]
    header_indent = len(header_line) - len(header_line.lstrip())
    section: list[str] = []
    for line in lines[header_index + 1 :]:
        stripped = line.strip()
        if not stripped:
            section.append(line)
            continue
        indentation = len(line) - len(line.lstrip())
        if indentation <= header_indent and not stripped.startswith("#"):
            break
        section.append(line)
    return "\n".join(section)


def _one_intent_token(body: str, key: str, label: str) -> str:
    matches = re.findall(
        rf"(?:^|\s){re.escape(key)}=([^\s}}]+)(?=\s|$)",
        body,
    )
    if len(matches) != 1:
        raise ServiceStartQueueError(
            f"{label} must contain exactly one parseable {key}= token, "
            f"found {len(matches)}"
        )
    return matches[0]


def _parse_delivered_starts(section: str | None) -> tuple[DeliveredStart, ...]:
    if section is None or not section.strip():
        return ()

    matches = list(DELIVERED_START_HEADER.finditer(section))
    raw_header_count = len(ANY_DELIVERED_START_HEADER.findall(section))
    if raw_header_count != len(matches):
        raise ServiceStartQueueError(
            "Delivered Starts contains an unparseable start header"
        )
    if not matches:
        raise ServiceStartQueueError(
            "Delivered Starts contains content but no parseable entries"
        )

    starts: list[DeliveredStart] = []
    for position, match in enumerate(matches):
        entry_end = (
            matches[position + 1].start()
            if position + 1 < len(matches)
            else len(section)
        )
        entry = section[match.start() : entry_end]
        index = int(match.group("index"))
        start_id = int(match.group("start_id"))

        delivery_counts = DELIVERY_COUNT.findall(match.group("tail"))
        if len(delivery_counts) != 1:
            raise ServiceStartQueueError(
                f"Delivered Start #{index} id={start_id} must contain exactly "
                f"one positive dxc, found {len(delivery_counts)}"
            )
        delivery_count = int(delivery_counts[0])

        intents = list(INTENT_LINE.finditer(entry))
        if len(intents) != 1:
            raise ServiceStartQueueError(
                f"Delivered Start #{index} id={start_id} must contain exactly "
                f"one parseable Intent, found {len(intents)}"
            )
        intent_body = intents[0].group("body")
        action = _one_intent_token(
            intent_body,
            "act",
            f"Delivered Start #{index} id={start_id}",
        )
        component = _one_intent_token(
            intent_body,
            "cmp",
            f"Delivered Start #{index} id={start_id}",
        )
        normalized_component = _normalize_component(
            component,
            f"Delivered Start #{index} id={start_id} Intent",
        )
        if normalized_component != NORMALIZED_SERVICE_COMPONENT:
            raise ServiceStartQueueError(
                f"Delivered Start #{index} id={start_id} targets the wrong "
                f"component: {component!r}"
            )
        action_kind = DURABLE_ACTION_KINDS.get(action)
        if action_kind is None:
            raise ServiceStartQueueError(
                f"Delivered Start #{index} id={start_id} uses a non-durable "
                f"action: {action!r}"
            )
        starts.append(
            DeliveredStart(
                index=index,
                start_id=start_id,
                delivery_count=delivery_count,
                action=action,
                action_kind=action_kind,
            )
        )

    indexes = [start.index for start in starts]
    if indexes != list(range(len(starts))):
        raise ServiceStartQueueError(
            "Delivered Start indexes must be unique, zero-based, and contiguous: "
            f"{indexes}"
        )
    start_ids = [start.start_id for start in starts]
    if len(set(start_ids)) != len(start_ids):
        raise ServiceStartQueueError(
            f"Delivered Starts contains duplicate IDs: {start_ids}"
        )
    return tuple(starts)


def verify_service_start_queue(
    snapshot: str,
    *,
    api_level: int = 35,
    require_empty: bool = False,
    require_empty_not_sticky: bool = False,
    require_one_redelivery: bool = False,
) -> ServiceStartQueue:
    if sum(
        (require_empty, require_empty_not_sticky, require_one_redelivery)
    ) > 1:
        raise ServiceStartQueueError(
            "Service start queue policies are mutually exclusive"
        )
    if api_level < 29 or api_level > 100:
        raise ServiceStartQueueError(f"Android API level is unsupported: {api_level}")
    service_block = _target_service_block(snapshot)
    delivered_starts = _parse_delivered_starts(
        _delivered_section(service_block)
    )
    queue = ServiceStartQueue(
        start_command_result=_one_start_command_result(
            service_block,
            api_level=api_level,
            delivered_starts=delivered_starts,
        ),
        delivered_starts=delivered_starts,
    )

    delivered_count = len(queue.delivered_starts)
    if require_one_redelivery:
        if delivered_count != 1:
            raise ServiceStartQueueError(
                "strict redelivery policy requires exactly one Delivered Start, "
                f"found {delivered_count}"
            )
        if queue.start_command_result != START_REDELIVER_INTENT:
            raise ServiceStartQueueError(
                "legacy redelivery policy requires startCommandResult=3, "
                f"found {queue.start_command_result}"
            )
    elif require_empty_not_sticky:
        if delivered_count != 0:
            raise ServiceStartQueueError(
                "isolated fallback policy requires an empty Delivered Starts queue, "
                f"found {delivered_count}"
            )
        if queue.start_command_result != START_NOT_STICKY:
            raise ServiceStartQueueError(
                "isolated fallback policy requires startCommandResult=2, "
                f"found {queue.start_command_result}"
            )
    else:
        if delivered_count != 0:
            raise ServiceStartQueueError(
                "sticky start policy requires an empty Delivered Starts queue, "
                f"found {delivered_count}"
            )
        if queue.start_command_result != START_STICKY:
            raise ServiceStartQueueError(
                "sticky start policy requires startCommandResult=1, "
                f"found {queue.start_command_result}"
            )
    return queue


def render_evidence(
    queue: ServiceStartQueue,
    *,
    require_empty: bool,
    require_empty_not_sticky: bool,
    require_one_redelivery: bool,
) -> str:
    starts = queue.delivered_starts
    if require_one_redelivery:
        policy = "legacy_exactly_one_redelivery"
    elif require_empty_not_sticky:
        policy = "empty_not_sticky_isolated_fallback"
    else:
        policy = "empty_sticky"
    start_mode = {
        START_STICKY: "sticky",
        START_NOT_STICKY: "not_sticky",
        START_REDELIVER_INTENT: "redeliver_intent",
    }.get(queue.start_command_result, "other")
    rendered = [
        f"schema={SCHEMA}",
        "service_start_queue_contract=passed",
        "service_start_queue_read_only=true",
        f"service_start_queue_component={SERVICE_COMPONENT}",
        f"service_start_queue_policy={policy}",
        "service_start_queue_explicit_require_empty="
        f"{str(require_empty).lower()}",
        "service_start_queue_explicit_require_empty_not_sticky="
        f"{str(require_empty_not_sticky).lower()}",
        "service_start_queue_start_command_result="
        f"{queue.start_command_result}",
        f"service_start_queue_start_mode={start_mode}",
        f"service_start_queue_delivered_start_count={len(starts)}",
        "service_start_queue_delivered_start_ids="
        + (",".join(str(start.start_id) for start in starts) or "none"),
        "service_start_queue_dxc_values="
        + (",".join(str(start.delivery_count) for start in starts) or "none"),
        "service_start_queue_action_kinds="
        + (",".join(start.action_kind for start in starts) or "none"),
        "service_start_queue_intent_actions="
        + (",".join(start.action for start in starts) or "none"),
    ]
    for start in starts:
        prefix = f"service_start_queue_start_{start.index}"
        rendered.extend(
            (
                f"{prefix}_id={start.start_id}",
                f"{prefix}_dxc={start.delivery_count}",
                f"{prefix}_action_kind={start.action_kind}",
                f"{prefix}_intent_action={start.action}",
                f"{prefix}_intent_component={SERVICE_COMPONENT}",
            )
        )
    return "\n".join(rendered) + "\n"


def _parse_args(argv: list[str]) -> argparse.Namespace:
    parser = argparse.ArgumentParser(
        description=(
            "Verify the bounded framework start queue from a "
            "captured NetpilotVpnService dumpsys snapshot."
        )
    )
    parser.add_argument("--input", required=True, type=Path)
    parser.add_argument("--api-level", type=int, default=35)
    policies = parser.add_mutually_exclusive_group()
    policies.add_argument(
        "--require-empty",
        action="store_true",
        help=(
            "Explicitly require startCommandResult=1 and no Delivered Starts; "
            "this is also the default policy."
        ),
    )
    policies.add_argument(
        "--require-empty-not-sticky",
        action="store_true",
        help=(
            "Debug fallback isolation: require startCommandResult=2 and no "
            "Delivered Starts."
        ),
    )
    policies.add_argument(
        "--require-one-redelivery",
        action="store_true",
        help=(
            "Legacy evidence mode: require exactly one durable Delivered Start "
            "and startCommandResult=3."
        ),
    )
    return parser.parse_args(argv)


def main(argv: list[str] | None = None) -> int:
    args = _parse_args(sys.argv[1:] if argv is None else argv)
    try:
        snapshot = args.input.read_text(encoding="utf-8", errors="replace")
        queue = verify_service_start_queue(
            snapshot,
            api_level=args.api_level,
            require_empty=args.require_empty,
            require_empty_not_sticky=args.require_empty_not_sticky,
            require_one_redelivery=args.require_one_redelivery,
        )
    except (OSError, ServiceStartQueueError) as error:
        detail = " ".join(str(error).splitlines())
        print(
            "service_start_queue_contract=failed",
            file=sys.stderr,
        )
        print(
            f"service_start_queue_error={detail}",
            file=sys.stderr,
        )
        return 1

    print(
        render_evidence(
            queue,
            require_empty=args.require_empty,
            require_empty_not_sticky=args.require_empty_not_sticky,
            require_one_redelivery=args.require_one_redelivery,
        ),
        end="",
    )
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
