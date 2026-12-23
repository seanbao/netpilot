#!/usr/bin/env python3
"""Independent, fail-closed current-authority E1/E2/E3 L2 report verifier.

No network, native state mutation, Go subprocess or protobuf dependency.  The
descriptor-driven wire reader is intentionally bounded and rejects unknown,
duplicate-singular and conflicting-oneof fields.  This is an evidence joiner,
not a capability verifier: serialized Current flags cannot mint authority.
`--audit-smoke` exposes layer errors, but NEVER awards full acceptance.
"""
from __future__ import annotations

import argparse
import base64
import hashlib
import ipaddress
import json
import re
import ssl
import struct
from collections import Counter
from datetime import datetime
from pathlib import Path
from urllib.parse import urlsplit

V1_SHA = "8a2c8463e988ecd37175085d240ce2fd4ef0851cdbb9b92ad3f59a826c7fc0b9"
V2_SHA = "b72eb174da6c57d54e03931fdddcbbd9289cc230038b854a6c1899d6d351aa30"
# Each reader binds one exact descriptor AND envelope fingerprint. Selecting a
# historical reader is explicit; the current reader never auto-detects an old
# schema or upgrades old reports. Original report/verifier identities stay intact.
SCHEMA_SHA = "cff21ae04dc8a11fcb8402e131eb69df189b895635ff34b6869da32096ac4e25"
HISTORICAL_PRE_VPN_CONTINUITY_SCHEMA_SHA = "224c0ef5a8b8f271c2c866a50e0a3ac3bcc96df60e4b1c8ecae42a833cdef9be"
HISTORICAL_PRE_TCP_CONNECT_SCHEMA_SHA = "ca80b13901e6ac7c187925b102fb08f0a25b8ec18d7e97f02428bd6580ad5ae1"
HISTORICAL_PRE_PACING_SCHEMA_SHA = "5d3f363dfdf744c01b3962a74df0828b4c7b0172d6d8f000d317ae9519fee4a7"
HISTORICAL_PRE_CONTEXT_SCHEMA_SHA = "0f26843f68615b07afa2d3b83d1ced0d4b9ec34f73859b754b133eb94ea87b45"
HISTORICAL_PRE_STARTUP_CHECK_SCHEMA_SHA = "08f7cb153cb1649d6e3458daf1facbd4d507a263f0afc1f176a07f16d1121df7"
HISTORICAL_PRE_HANDSHAKE_SCHEMA_SHA = "f83f5627be16af3370ce0ed2bf334be48f34e94f88efd889c9ced521aabc8cb2"
HISTORICAL_PRE_RACE_SKIP_SCHEMA_SHA = "f9c3949d336be8deb2d21ef15a0b98f35e6e92fa81a30dd97945e05151646afe"
HISTORICAL_PRE_DIRECT_FAMILY_SCHEMA_SHA = "c9388e9c5f3ed71c148764d26f72e803ad0288cee05f65ed82f8b5c0f0c41041"
HISTORICAL_PRE_SELECTION_DETAIL_SCHEMA_SHA = "d71f24c9fb46b8aa54fad9b00cc222afb00bdaf2477d4373f652e78156def6bf"
HISTORICAL_PRE_MONITOR_BATCH_SCHEMA_SHA = "367742cc6640028633a7d85a35ac7dd7fb30e9a1f92b6e2748980a626fe2bc08"
HISTORICAL_PRE_TLS_RACE_SCHEMA_SHA = "a7decc40f0ccd27d018af4b837034524b61397c15d62a09b79333808bff90951"
HISTORICAL_PRE_LIVE_SELECTORS_SCHEMA_SHA = "25f703ec7d12009bf28b946a23c35bce56748ea50e344eb0f38652e79ad898aa"
HISTORICAL_PRE_SELECTOR_OVERRIDES_SCHEMA_SHA = "fa1717cbcc90764e303c58f01b7c88b5fe30f42d2621880c4f7fcfe07773edee"
HISTORICAL_PRE_ROUTE_SOURCE_SCHEMA_SHA = "574df6b9d6d3521db0ef9270567c3b8bb17ce296e8d84d9078f025d1fbe0b1f0"
HISTORICAL_PRE_TRUSTED_LAN_SUBSCRIPTION_SCHEMA_SHA = "75b9ca5963a314ad12416f48c52862297124a6f98df285278aa9a0efee5de07b"
HISTORICAL_PRE_SUBSCRIPTION_CHECK_SCHEMA_SHA = "ed03751571368d80505cc4d7de042a679408515cb9d14691b6b6307849c50504"
HISTORICAL_PRE_PROFILE_INTRODUCTION_SCHEMA_SHA = "66d60a49380790429f1a97773bb7b7f11b46b404e1d09081153b5ece70b0b6e8"
HISTORICAL_PRE_ADDRESS_LOOKUP_SCHEMA_SHA = "5adc43c712acef43c49f40aafd9265576b6b3fb1da39098a4113f4b8b1fb20fa"
HISTORICAL_PRE_DRAFT_METADATA_SCHEMA_SHA = "acec89af195f7f17931dee75da2645327cf5c8bbfa3f9583695f4e47b3ae5479"
HISTORICAL_PRE_RECEIPT_SCHEMA_SHA = "8c15be426843b79faec1f4105e4a3d9050e348b8c933d74d07224a6627e971c7"
HISTORICAL_P11_SCHEMA_SHA = "3080db6d04f2b02132fd754bc1a506aa93b61a546a44ab61813b2662f0e9af48"
HISTORICAL_OWNER_CYCLE_SCHEMA_SHA = "d4fda0574594aeee54406b080a271a0fc9071cdd4fa4378b3edfb056f92e1c11"
HISTORICAL_AUTHORITY_SCHEMA_SHA = "ccf9eb9e94212d571dabc615f59f701bb143c59f073ffca820f4e6f87f2e5a46"
HISTORICAL_SIX_COUNT_SCHEMA_SHA = "d52e035864bb0c552f618cf6a44ad10ecf9d175604fd9b46ed6c695c961241ad"
ARMS = ("original_yaml", "native_fallback", "scoped_netpilot")
SCENARIOS = ("E1", "E2", "E3")
MAX_JSON = 128 * 1024 * 1024
MAX_WIRE = 1024 * 1024
EVIDENCE = "L2_actual_native_sockets_test_owned_retained_lifecycle_NOT_physical_TUN_or_public"
REPO = Path(__file__).resolve().parents[2]


class Rejected(ValueError):
    """The message is a safe fixed label, never user data or decoded wire."""


def need(condition, label):
    if not condition:
        raise Rejected(label)


def integer(value, label, minimum=0, maximum=(1 << 63) - 1):
    need(type(value) is int and minimum <= value <= maximum, label)
    return value


def sha(value):
    if isinstance(value, str):
        value = value.encode("utf-8")
    return hashlib.sha256(value).hexdigest()


def digest(value, label):
    need(isinstance(value, str) and re.fullmatch(r"sha256:[0-9a-f]{64}", value), label)
    return value


def go_json(value, *, sort=False):
    # Go encoding/json escapes HTML and the two JavaScript line separators.
    result = json.dumps(value, ensure_ascii=False, separators=(",", ":"), sort_keys=sort,
                        allow_nan=False)
    for before, after in (("<", r"\u003c"), (">", r"\u003e"), ("&", r"\u0026"),
                          ("\u2028", r"\u2028"), ("\u2029", r"\u2029")):
        result = result.replace(before, after)
    return result.encode("utf-8")


def json_bytes(body):
    need(len(body) <= MAX_JSON, "json_size_bound")

    def pairs(items):
        result = {}
        for key, value in items:
            need(key not in result, "json_duplicate_key")
            result[key] = value
        return result

    def constant(_):
        raise Rejected("json_nonfinite_number")

    try:
        return json.loads(body, object_pairs_hook=pairs, parse_constant=constant)
    except (UnicodeDecodeError, json.JSONDecodeError, RecursionError) as exc:
        raise Rejected("json_invalid") from exc


def read_json(path):
    need(path.is_file() and not path.is_symlink(), "required_evidence_file_missing")
    need(path.stat().st_size <= MAX_JSON, "json_size_bound")
    return json_bytes(path.read_bytes())


def b64(value, limit=MAX_WIRE):
    need(isinstance(value, str) and len(value) <= ((limit + 2) // 3) * 4, "base64_size_bound")
    try:
        body = base64.b64decode(value, validate=True)
    except (ValueError, TypeError) as exc:
        raise Rejected("base64_invalid") from exc
    need(len(body) <= limit and base64.b64encode(body).decode() == value, "base64_canonical_bound")
    return body


def varint(data, pos):
    result = 0
    for shift in range(0, 70, 7):
        need(pos < len(data), "protobuf_truncated_varint")
        byte = data[pos]
        pos += 1
        result |= (byte & 127) << shift
        if byte < 128:
            need(result < 1 << 64, "protobuf_varint_overflow")
            return result, pos
    raise Rejected("protobuf_varint_bound")


def wire(data):
    pos = 0
    while pos < len(data):
        tag, pos = varint(data, pos)
        number, kind = tag >> 3, tag & 7
        need(0 < number < 1 << 29, "protobuf_field_number")
        if kind == 0:
            value, pos = varint(data, pos)
        elif kind in (1, 5):
            size = 8 if kind == 1 else 4
            need(pos + size <= len(data), "protobuf_truncated_fixed")
            value, pos = data[pos:pos + size], pos + size
        elif kind == 2:
            size, pos = varint(data, pos)
            need(pos + size <= len(data), "protobuf_truncated_length")
            value, pos = data[pos:pos + size], pos + size
        else:
            raise Rejected("protobuf_groups_not_supported")
        yield number, kind, value


def numbered(data):
    result = {}
    for number, _, value in wire(data):
        result.setdefault(number, []).append(value)
    return result


def descriptor_text(fields, number, default=""):
    return fields.get(number, [default.encode()])[0].decode("utf-8")


class Protocol:
    """Current descriptor only; no permissive or last-field-wins mode.

    The reviewed 8c15 addition carries stable-underlay and RULE-SET-provider
    proofs. Decoding an absent proof does not invent one or establish recovery
    authority. P11 bytes remain isolated behind HistoricalP11Protocol.
    """

    SCHEMA_SHA = SCHEMA_SHA
    DESCRIPTOR_HASH_ERROR = "current_schema_descriptor_hash"

    def __init__(self, descriptor):
        need(sha(descriptor) == self.SCHEMA_SHA, self.DESCRIPTOR_HASH_ERROR)
        self.messages, self.enums = {}, {}
        for raw in numbered(descriptor).get(1, []):
            fields = numbered(raw)
            prefix = descriptor_text(fields, 2) + "."
            for message in fields.get(4, []):
                self.register_message(message, prefix)
            for enum in fields.get(5, []):
                self.register_enum(enum, prefix)
        self.fingerprint = "sha256:" + self.SCHEMA_SHA

    def register_enum(self, body, prefix):
        fields = numbered(body)
        name = prefix + descriptor_text(fields, 1)
        values = {}
        for raw in fields.get(2, []):
            item = numbered(raw)
            number = item[2][0]
            if number >= 1 << 31:
                number -= 1 << 32
            values[number] = descriptor_text(item, 1)
        self.enums[name] = values

    def register_message(self, body, prefix):
        fields = numbered(body)
        name = prefix + descriptor_text(fields, 1)
        rows = {}
        for raw in fields.get(2, []):
            item = numbered(raw)
            rows[item[3][0]] = {
                "name": descriptor_text(item, 1), "label": item[4][0], "type": item[5][0],
                "target": descriptor_text(item, 6).lstrip("."),
                "oneof": item.get(9, [None])[0], "optional": bool(item.get(17, [0])[0]),
            }
        self.messages[name] = rows
        for nested in fields.get(3, []):
            self.register_message(nested, name + ".")
        for enum in fields.get(4, []):
            self.register_enum(enum, name + ".")

    def scalar(self, field, kind, value, depth):
        t = field["type"]
        expected = 1 if t in (1, 6, 16) else 5 if t in (2, 7, 15) else 2 if t in (9, 11, 12) else 0
        need(kind == expected, "protobuf_field_wire_type")
        if t == 11:
            return self.decode(field["target"], value, depth + 1)
        if t == 9:
            try:
                return value.decode("utf-8")
            except UnicodeDecodeError as exc:
                raise Rejected("protobuf_string_utf8") from exc
        if t == 12:
            return value
        if t == 8:
            need(value in (0, 1), "protobuf_non_boolean")
            return bool(value)
        if t in (17, 18):
            need(t == 18 or value < 1 << 32, "protobuf_sint32_overflow")
            return (value >> 1) ^ -(value & 1)
        if t == 3 and value >= 1 << 63:
            value -= 1 << 64
        if t in (5, 14):
            # Go's protobuf decoder first truncates the legal 10-byte negative
            # varint to 32 bits, then sign-extends it. Subtracting 2^32 from the
            # original uint64 would incorrectly decode every negative int32.
            value &= 0xffffffff
            if value >= 1 << 31:
                value -= 1 << 32
        if t == 14:
            need(value in self.enums[field["target"]], "protobuf_unknown_current_enum")
        if t == 13:
            need(value < 1 << 32, "protobuf_uint32_overflow")
        if t == 1:
            return struct.unpack("<d", value)[0]
        if t == 2:
            return struct.unpack("<f", value)[0]
        if t in (6, 7, 15, 16):
            return int.from_bytes(value, "little", signed=t in (15, 16))
        return value

    def decode(self, name, body, depth=0):
        need(len(body) <= MAX_WIRE and depth <= 32, "protobuf_message_bound")
        if not name.startswith("netpilot."):
            name = "netpilot.v1." + name
        need(name in self.messages, "protobuf_unknown_message")
        fields, result, oneofs = self.messages[name], {}, set()
        for number, kind, value in wire(body):
            need(number in fields, "protobuf_unknown_current_field")
            field = fields[number]
            key = field["name"]
            if field["label"] != 3:
                need(key not in result, "protobuf_duplicate_singular")
                if field["oneof"] is not None:
                    need(field["oneof"] not in oneofs, "protobuf_conflicting_oneof")
                    oneofs.add(field["oneof"])
            if field["label"] == 3 and kind == 2 and field["type"] not in (9, 11, 12):
                expected = 1 if field["type"] in (1, 6, 16) else 5 if field["type"] in (2, 7, 15) else 0
                pos, values = 0, []
                while pos < len(value):
                    if expected == 0:
                        item, pos = varint(value, pos)
                    else:
                        size = 8 if expected == 1 else 4
                        need(pos + size <= len(value), "protobuf_packed_truncated")
                        item, pos = value[pos:pos + size], pos + size
                    values.append(self.scalar(field, expected, item, depth))
                result.setdefault(key, []).extend(values)
            else:
                item = self.scalar(field, kind, value, depth)
                if field["label"] == 3:
                    result.setdefault(key, []).append(item)
                else:
                    result[key] = item
        return result

    def operation_number(self, name):
        return next(number for number, field in self.messages["netpilot.v1.ExecuteRequest"].items()
                    if field["name"] == name)

    def canonical_mutation(self, name, value):
        """Independent oracle for the existing Go canonical presence contract."""
        if not name.startswith("netpilot."):
            name = "netpilot.v1." + name
        by_name = {f["name"]: f for f in self.messages[name].values()}
        result = {}
        for key, item in value.items():
            need(key in by_name, "mutation_unknown_field")
            field = by_name[key]
            if field["label"] == 3:
                if not item:
                    continue
                result[key] = item
                continue
            if field["type"] == 11:
                result[key] = self.canonical_mutation(field["target"], item)
                continue
            # proto3 nonoptional scalar Has is false for the default value,
            # even if that default was explicitly encoded on the wire. Optional
            # scalar/oneof presence, including false/zero, is retained.
            if not field["optional"] and field["oneof"] is None and item in ("", b"", 0, False):
                continue
            if field["type"] == 14:
                need(item in self.enums[field["target"]], "mutation_unknown_enum")
                item = self.enums[field["target"]][item]
            if field["type"] == 12:
                item = base64.b64encode(item).decode()
            result[key] = item
        return result


class HistoricalPreVPNContinuityProtocol(Protocol):
    """8377 descriptor before Android VPN continuity diagnostics."""

    SCHEMA_SHA = HISTORICAL_PRE_VPN_CONTINUITY_SCHEMA_SHA
    DESCRIPTOR_HASH_ERROR = "historical_pre_vpn_continuity_schema_descriptor_hash"


class HistoricalPreTCPConnectProtocol(Protocol):
    """8376 descriptor, before the plain TCP connect race detail."""

    SCHEMA_SHA = HISTORICAL_PRE_TCP_CONNECT_SCHEMA_SHA
    DESCRIPTOR_HASH_ERROR = "historical_pre_tcp_connect_schema_descriptor_hash"


class HistoricalPrePacingProtocol(Protocol):
    """Original 8369 descriptor before additional selection details."""

    SCHEMA_SHA = HISTORICAL_PRE_PACING_SCHEMA_SHA
    DESCRIPTOR_HASH_ERROR = "historical_pre_pacing_schema_descriptor_hash"


class HistoricalPreContextProtocol(Protocol):
    """8368 descriptor, before display-only selection context and prior timings."""

    SCHEMA_SHA = HISTORICAL_PRE_CONTEXT_SCHEMA_SHA
    DESCRIPTOR_HASH_ERROR = "historical_pre_context_schema_descriptor_hash"


class HistoricalPreStartupCheckProtocol(Protocol):
    """Original 8362/8363 receipts, before the device-local startup check opt-out."""

    SCHEMA_SHA = HISTORICAL_PRE_STARTUP_CHECK_SCHEMA_SHA
    DESCRIPTOR_HASH_ERROR = "historical_pre_startup_check_schema_descriptor_hash"


class HistoricalPreHandshakeProtocol(Protocol):
    """Last descriptor before explicitly authorized background measurements."""

    SCHEMA_SHA = HISTORICAL_PRE_HANDSHAKE_SCHEMA_SHA
    DESCRIPTOR_HASH_ERROR = "historical_pre_handshake_schema_descriptor_hash"


class HistoricalPreRaceSkipProtocol(Protocol):
    """Final descriptor before the optional TCP race diagnostic."""

    SCHEMA_SHA = HISTORICAL_PRE_RACE_SKIP_SCHEMA_SHA
    DESCRIPTOR_HASH_ERROR = "historical_pre_race_skip_schema_descriptor_hash"


class HistoricalPreDirectFamilyProtocol(Protocol):
    """Final descriptor before adding direct network family information."""

    SCHEMA_SHA = HISTORICAL_PRE_DIRECT_FAMILY_SCHEMA_SHA
    DESCRIPTOR_HASH_ERROR = "historical_pre_direct_family_schema_descriptor_hash"


class HistoricalPreSelectionDetailProtocol(Protocol):
    """Final descriptor before the download selection reasons were split."""

    SCHEMA_SHA = HISTORICAL_PRE_SELECTION_DETAIL_SCHEMA_SHA
    DESCRIPTOR_HASH_ERROR = "historical_pre_selection_detail_schema_descriptor_hash"


class HistoricalPreMonitorBatchProtocol(Protocol):
    """Exact schema preceding the bounded OP123 monitor batch."""

    SCHEMA_SHA = HISTORICAL_PRE_MONITOR_BATCH_SCHEMA_SHA
    DESCRIPTOR_HASH_ERROR = "historical_pre_monitor_batch_schema_descriptor_hash"


class HistoricalPreTLSRaceProtocol(Protocol):
    """Exact descriptor preceding the optional scoped TLS race observation."""

    SCHEMA_SHA = HISTORICAL_PRE_TLS_RACE_SCHEMA_SHA
    DESCRIPTOR_HASH_ERROR = "historical_pre_tls_race_schema_descriptor_hash"


class HistoricalPreLiveSelectorsProtocol(Protocol):
    """Exact V2 descriptor before the live selector and QUIC contract additions."""

    SCHEMA_SHA = HISTORICAL_PRE_LIVE_SELECTORS_SCHEMA_SHA
    DESCRIPTOR_HASH_ERROR = "historical_pre_live_selectors_schema_descriptor_hash"


class HistoricalPreSelectorOverridesProtocol(Protocol):
    """Exact descriptor before selector overrides and additive UDP diagnostics."""

    SCHEMA_SHA = HISTORICAL_PRE_SELECTOR_OVERRIDES_SCHEMA_SHA
    DESCRIPTOR_HASH_ERROR = "historical_pre_selector_overrides_schema_descriptor_hash"


class HistoricalPreRouteSourceProtocol(Protocol):
    """Exact descriptor before per-connection route source was recorded."""

    SCHEMA_SHA = HISTORICAL_PRE_ROUTE_SOURCE_SCHEMA_SHA
    DESCRIPTOR_HASH_ERROR = "historical_pre_route_source_schema_descriptor_hash"


class HistoricalPreTrustedLANSubscriptionProtocol(Protocol):
    """Exact 8253 schema before trusted LAN subscriptions."""

    SCHEMA_SHA = HISTORICAL_PRE_TRUSTED_LAN_SUBSCRIPTION_SCHEMA_SHA
    DESCRIPTOR_HASH_ERROR = "historical_pre_trusted_lan_subscription_schema_descriptor_hash"


class HistoricalPreSubscriptionCheckProtocol(Protocol):
    """Exact 8250 schema before Android subscription check settings."""

    SCHEMA_SHA = HISTORICAL_PRE_SUBSCRIPTION_CHECK_SCHEMA_SHA
    DESCRIPTOR_HASH_ERROR = "historical_pre_subscription_check_schema_descriptor_hash"


class HistoricalPreProfileIntroductionProtocol(Protocol):
    """Exact 8239 schema before the persisted import guide."""

    SCHEMA_SHA = HISTORICAL_PRE_PROFILE_INTRODUCTION_SCHEMA_SHA
    DESCRIPTOR_HASH_ERROR = "historical_pre_profile_introduction_schema_descriptor_hash"


class HistoricalPreAddressLookupProtocol(Protocol):
    """Exact schema before retained-address reads; never current acceptance."""

    SCHEMA_SHA = HISTORICAL_PRE_ADDRESS_LOOKUP_SCHEMA_SHA
    DESCRIPTOR_HASH_ERROR = "historical_pre_address_lookup_schema_descriptor_hash"


class HistoricalPreDraftMetadataProtocol(Protocol):
    """Exact pre-local-draft-catalog schema; never current acceptance."""

    SCHEMA_SHA = HISTORICAL_PRE_DRAFT_METADATA_SCHEMA_SHA
    DESCRIPTOR_HASH_ERROR = "historical_pre_draft_metadata_schema_descriptor_hash"


class HistoricalPreReceiptProtocol(Protocol):
    """Exact pre-OP117-receipt descriptor; never a current-schema fallback."""

    SCHEMA_SHA = HISTORICAL_PRE_RECEIPT_SCHEMA_SHA
    DESCRIPTOR_HASH_ERROR = "historical_pre_receipt_schema_descriptor_hash"


class HistoricalP11Protocol(Protocol):
    """Exact P11 descriptor before recovery proofs; never current acceptance."""

    SCHEMA_SHA = HISTORICAL_P11_SCHEMA_SHA
    DESCRIPTOR_HASH_ERROR = "historical_p11_schema_descriptor_hash"


class HistoricalOwnerCycleProtocol(Protocol):
    """Exact original owner-cycle descriptor; never a current-schema fallback."""

    SCHEMA_SHA = HISTORICAL_OWNER_CYCLE_SCHEMA_SHA
    DESCRIPTOR_HASH_ERROR = "historical_owner_cycle_schema_descriptor_hash"


class HistoricalAuthorityProtocol(Protocol):
    """Exact pre-profile-settings authority descriptor; never current acceptance."""

    SCHEMA_SHA = HISTORICAL_AUTHORITY_SCHEMA_SHA
    DESCRIPTOR_HASH_ERROR = "historical_authority_schema_descriptor_hash"


class HistoricalSixCountProtocol(Protocol):
    """Exact six-count descriptor before P11 history fields; never inferred."""

    SCHEMA_SHA = HISTORICAL_SIX_COUNT_SCHEMA_SHA
    DESCRIPTOR_HASH_ERROR = "historical_six_count_schema_descriptor_hash"


def schedule(global_run):
    need(isinstance(global_run, str) and re.fullmatch(r"[0-9a-f]{16}", global_run), "global_run_identity")
    result, state = [], 20261004
    for scenario in SCENARIOS:
        for block in range(1, 21):
            order = list(ARMS)
            for i in (2, 1):
                state = (state ^ (state << 13)) & 0xffffffff
                state = (state ^ (state >> 17)) & 0xffffffff
                state = (state ^ (state << 5)) & 0xffffffff
                j = state % (i + 1)
                order[i], order[j] = order[j], order[i]
            cells = {}
            for arm in ARMS:
                cells[arm] = []
                targets = ["A"] if scenario == "E1" else ["B"] if scenario == "E2" else ["A", "B"] if block % 2 else ["B", "A"]
                for phase in ("cold", "warm"):
                    for ordinal, target in enumerate(targets, 1):
                        identity = f"{global_run}/{scenario}/{block}/{arm}/{phase}/{ordinal}/{target}"
                        cells[arm].append(dict(scenario=scenario, block=block, arm=arm, phase=phase,
                                               ordinal=ordinal, target=target, request_id="req-" + sha(identity)[:32]))
            result.append((scenario, block, order, cells))
    return result


def grid(rows):
    need(isinstance(rows, list) and len(rows) == 480, "full_480_rows_required")
    seen, counts = set(), Counter()
    for row in rows:
        cell = row["cell"]
        key = (cell["scenario"], cell["block"], cell["arm"], cell["phase"], cell["target"])
        need(cell["request_id"] not in seen, "duplicate_request_id")
        seen.add(cell["request_id"])
        counts[key[0], key[2], key[3], key[4]] += 1
    expected = {(scenario, arm, phase, target) for scenario in SCENARIOS for arm in ARMS
                for phase in ("cold", "warm") for target in (["A"] if scenario == "E1" else ["B"] if scenario == "E2" else ["A", "B"])}
    need(set(counts) == expected and len(counts) == 24 and set(counts.values()) == {20}, "full_24_cells_20_required")


def target_identity(pair_id, target):
    return {"kind": "domain", "value": f"{'alpha' if target == 'A' else 'beta'}.business.{pair_id}.targetlab.test",
            "port": 8443 if target == "A" else 8445, "protocol": "tcp", "family": "any"}


def pem_sha(pem):
    need(isinstance(pem, str) and pem.count("-----BEGIN CERTIFICATE-----") == 1, "single_public_certificate")
    try:
        return sha(ssl.PEM_cert_to_DER_cert(pem))
    except (ValueError, TypeError) as exc:
        raise Rejected("public_certificate_invalid") from exc


def validate_pair(pair, order, cells):
    scenario, block, global_run = pair["scenario"], pair["block"], pair["global_run_id"]
    pair_id = sha(f"{global_run}/{scenario}/{block}")[:16]
    plan, manifest = pair["stable_fixture_plan"], pair["expected_manifest"]
    need(pair["contract_sha256"] == V1_SHA and pair["extension_sha256"] == V2_SHA, "pair_contract_hash")
    need(pair["arm_order"] == order and pair["requests"] == cells, "seeded_exact_schedule")
    need(type(plan["version"]) is int and plan["version"] == 2 and plan["pair_id"] == manifest["run_id"] == pair_id, "same_pair_run_id")
    ports = {"BusinessPublic": 8443, "BusinessPrivate": 8444, "BusinessRefusal": 8445,
             "CalibrationPublic": 9443, "CalibrationPrivate": 9444, "CalibrationRefusal": 9445,
             "Proxy": 3128, "DNS": 1053}
    need(plan["address"] == "198.51.100.20" and all(type(plan.get(k)) is int and plan[k] == v for k, v in ports.items()), "same_pair_actual_ports")
    need(manifest["proxy_address"] == "198.51.100.20:3128" and manifest["dns_address"] == "198.51.100.20:1053", "same_pair_actual_candidate_endpoints")
    need(manifest["host_os"] == "linux" and type(manifest["schema_version"]) is int and manifest["schema_version"] == 1, "manifest_host_layer")
    need(manifest["ca_pem"] == plan["ca_pem"] and pem_sha(plan["ca_pem"]) == plan["CASHA256"] and
         pem_sha(plan["certificate_pem"]) == plan["LeafSHA256"], "same_pair_CA_leaf_material")
    targets = {(x["name"], x["scope"]): x for x in manifest["targets"]}
    need(len(targets) == len(manifest["targets"]) == 10, "actual_target_manifest_matrix")
    for scope in ("business", "calibration"):
        for name in ("alpha", "beta", "health", "gamma", "delta"):
            target = targets[name, scope]
            port = (8445 if scope == "business" else 9445) if name == "beta" else (8443 if scope == "business" else 9443)
            need(target["url"] == f"https://{name}.{scope}.{pair_id}.targetlab.test:{port}" and
                 target["condition"] == ("direct_only" if name == "alpha" else "proxy_only" if name == "beta" else "both"), "actual_target_authority_condition")
    need(manifest["native_health_url"] == f"https://health.business.{pair_id}.targetlab.test:8443/v1/health", "native_health_authority")
    need(sha(pair["original_yaml"]) == pair["original_yaml_sha256"], "pair_original_yaml_hash")
    return pair_id


def expected_yaml(pair, fallback=False):
    ca = "".join("      " + line + "\n" for line in pair["expected_manifest"]["ca_pem"].rstrip("\n").split("\n"))
    group = "fallback" if fallback else "select"
    health = f"    url: {pair['expected_manifest']['native_health_url']}\n    interval: 0\n    lazy: false\n" if fallback else ""
    return ("mode: rule\nipv6: false\nallow-lan: false\nmixed-port: 0\nport: 0\nsocks-port: 0\nredir-port: 0\ntproxy-port: 0\ngeo-auto-update: false\nntp:\n  enable: false\niptables:\n  enable: false\ntls:\n  custom-certifactes:\n    - |\n" + ca +
            "dns:\n  enable: true\n  ipv6: false\n  nameserver: [udp://198.51.100.20:1053]\n  default-nameserver: [198.51.100.20]\nproxies:\n  - {name: controlled-proxy, type: http, server: 198.51.100.20, port: 3128}\nproxy-groups:\n  - name: Review\n    type: " + group + "\n    proxies: [controlled-proxy, DIRECT]\n" + health + "rules:\n  - MATCH,Review\n")


def socket(value):
    need(isinstance(value, str) and ":" in value, "socket_endpoint_missing")
    address, port = value.rsplit(":", 1)
    try:
        parsed = ipaddress.ip_address(address.strip("[]"))
        port = int(port)
    except ValueError as exc:
        raise Rejected("socket_endpoint_invalid") from exc
    need(parsed.version == 4 and 1 <= port <= 65535, "socket_endpoint_ipv4_port")
    return str(parsed), port


def response_contract(response, pair_id, request_id, name, scope, egress):
    payload = (f"netpilot-targetlab-v1:{pair_id}:{name}:{request_id}\n") * 64
    need(response["run_id"] == pair_id and response["request_id"] == request_id and
         response["target"] == name and response["scope"] == scope and response["egress"] == egress,
         "response_exact_identity")
    need(response["payload"] == payload and response["payload_sha256"] == sha(payload), "response_exact_payload")
    peer, local = socket(response["observed_peer"]), socket(response["observed_local"])
    private = egress == "CONTROLLED_PROXY" and name == "beta"
    # The proxy's real connection to beta's private backend is loopback, not
    # the public alias.  Both endpoints still require exact socket joins.
    need(peer[0] == ("127.0.0.1" if private else "198.51.100.20"), "source_actual_peer_ipv4")
    expected_local = ("127.0.0.1" if private else "198.51.100.20",
                      (8444 if private else 8443) if scope in ("business", "health_check") else (9444 if private else 9443))
    need(local == expected_local, "source_actual_local_endpoint")
    need(bool(response.get("connection_id")) == (egress == "CONTROLLED_PROXY"), "response_proxy_identity_presence")


def join_source(response, request_id, sources):
    found = [x for x in sources if x["response"]["request_id"] == request_id]
    need(len(found) == 1, "missing_or_replayed_origin_receipt")
    receipt = found[0]
    need(receipt["response"] == response and receipt["method"] == "GET", "origin_exact_response_method")
    return receipt


def join_proxy(response, authority, scope, proxies):
    matches = [x for x in proxies if x["connection_id"] == response["connection_id"]]
    need(len(matches) == 1, "missing_or_replayed_proxy_receipt")
    proxy = matches[0]
    need(proxy["authority"] == authority and proxy["scope"] == scope and proxy["outcome"] == "connected" and
         proxy["outbound_local"] == response["observed_peer"] and proxy["outbound_remote"] == response["observed_local"], "wrong_proxy_socket_join")
    need(socket(proxy["observed_client"])[0] == "198.51.100.20", "proxy_actual_owned_client_socket")
    return proxy


def full_client(row, plan):
    required = ("body_bytes_base64", "body_bytes", "body_sha256", "http_status", "http_content_length",
                "http_transfer_encoding", "response_eof", "tls_verified", "tls_leaf_sha256")
    need(all(key in row for key in required), "full_client_evidence_missing")
    body = b64(row["body_bytes_base64"], 65536)
    need(0 < len(body) == integer(row["body_bytes"], "whole_body_size", 1, 65536) and
         row["body_sha256"] == sha(body), "wrong_body_hash_or_length")
    need(type(row["http_status"]) is int and row["http_status"] == 200 and
         type(row["http_content_length"]) is int and row["http_content_length"] == len(body) and
         row["http_transfer_encoding"] in (None, []) and row["response_eof"] is True,
         "whole_HTTP_status_length_transfer_EOF")
    need(row["tls_verified"] is True and row["tls_leaf_sha256"] == plan["LeafSHA256"], "whole_TLS_verified_leaf")
    response = json_bytes(body)
    need(isinstance(response, dict), "whole_body_response_object")
    return body, response


def validate_body(row, pair, sources, proxies):
    need(row["complete"] is True and row["failure"] == "", "false_complete_body")
    body, response = full_client(row, pair["stable_fixture_plan"])
    cell, identity = row["cell"], row["actual_target_identity"]
    egress = row["source_confirmed_egress"]
    need(egress in ("DIRECT", "CONTROLLED_PROXY"), "actual_egress_known")
    name = "alpha" if cell["target"] == "A" else "beta"
    response_contract(response, pair["stable_fixture_plan"]["pair_id"], cell["request_id"], name, "business", egress)
    need(row["verified_server_response"] == response, "client_server_response_copy_join")
    receipt = join_source(response, cell["request_id"], sources)
    need(row["source_receipt"] == receipt and receipt["body_bytes"] == len(body) and
         receipt["body_sha256"] == sha(body), "origin_client_full_body_join")
    need(row["actual_target_url"] == f"https://{identity['value']}:{identity['port']}", "actual_target_url_identity")
    if egress == "CONTROLLED_PROXY":
        proxy = join_proxy(response, urlsplit(row["actual_target_url"]).netloc, "business", proxies)
        need(row["proxy_receipt"] == proxy, "row_proxy_exact_receipt")
    else:
        need("proxy_receipt" not in row and not response.get("connection_id"), "DIRECT_has_no_proxy_receipt")
    return response


def validate_calibration(arm, pair):
    cal, sources, proxies = arm["Calibration"], arm["SourceReceipts"], arm["ProxyReceipts"] or []
    need(cal["run_id"] == arm["PairID"] and cal["scope"] == "isolated_host_calibration_only", "calibration_source_scope")
    attempts = cal["attempts"]
    need(len(attempts) == 10, "calibration_all_10_required")
    seen = set()
    expected_matrix = {(name, path) for name in ("alpha", "beta", "health", "gamma", "delta")
                       for path in ("DIRECT", "CONTROLLED_PROXY")}
    matrix = set()
    for attempt in attempts:
        name, path, request_id = attempt["target"], attempt["path"], attempt["request_id"]
        need(re.fullmatch(r"cal-[0-9a-f]{32}", request_id) and request_id not in seen, "calibration_unique_request_id")
        seen.add(request_id)
        need((name, path) not in matrix, "calibration_duplicate_cell")
        matrix.add((name, path))
        integer(attempt["elapsed_ms"], "calibration_deadline", 0, 5000)
        success = not (name == "alpha" and path == "CONTROLLED_PROXY" or name == "beta" and path == "DIRECT")
        need(attempt["expected_success"] is success and attempt["success"] is success and
             attempt["condition_confirmed"] is True, "calibration_actual_expected_condition")
        if success:
            body, response = full_client(attempt, pair["stable_fixture_plan"])
            response_contract(response, arm["PairID"], request_id, name, "calibration", path)
            need(attempt["outcome"] == "complete_https_response", "calibration_success_outcome")
            receipt = join_source(response, request_id, sources)
            need(receipt["body_bytes"] == len(body) and receipt["body_sha256"] == sha(body), "calibration_origin_body_join")
            if path == "CONTROLLED_PROXY":
                authority = f"{name}.calibration.{arm['PairID']}.targetlab.test:{9445 if name == 'beta' else 9443}"
                join_proxy(response, authority, "calibration", proxies)
                need(attempt["connection_id"] == response["connection_id"], "calibration_proxy_client_join")
        else:
            need(not any(x["response"]["request_id"] == request_id for x in sources), "calibration_negative_no_origin")
            if path == "CONTROLLED_PROXY":
                matching = [p for p in proxies if p["connection_id"] == attempt.get("connection_id")]
                need(attempt["outcome"] == "proxy_denied_before_connect" and len(matching) == 1, "calibration_typed_CONNECT502")
                p = matching[0]
                need(p["outcome"] == "denied_before_connect" and p["scope"] == "calibration" and
                     p["authority"] == f"alpha.calibration.{arm['PairID']}.targetlab.test:9443" and
                     not p.get("outbound_local") and not p.get("outbound_remote"), "calibration_denial_zero_upstream")
            else:
                need(attempt["outcome"] == "tcp_refused", "calibration_actual_kernel_refusal_not_timeout")
    need(matrix == expected_matrix, "calibration_exact_matrix")


def validate_permissions(value):
    expected = {"within_original_group": True, "proxy_to_direct": True,
                "direct_to_proxy": False, "active_probe": False, "hedge": False}
    need(all(key in value and value[key] is expected_value for key, expected_value in expected.items())
         and value.get("other_groups", []) == [], "explicit_permissions_exact_presence")


def mutation(q, answer, op, protocol):
    ref = q["mutation_ref"]
    receipt = answer["mutation"]
    need(receipt["ref"] == ref and receipt.get("state") == 3 and ref["operation"] == protocol.operation_number(op), "mutation_committed_exact_ref")
    parts = ref["logical_id"].split(":")
    need(len(parts) == 4 and parts[0] == "m1" and parts[1:3] == [str(ref["created_unix_ms"]), str(ref["expires_unix_ms"])] and
         re.fullmatch(r"[0-9a-f]{32}", parts[3]) and ref["created_unix_ms"] < receipt["terminal_unix_ms"] + 1 <= ref["expires_unix_ms"], "mutation_horizon")
    # Confirm/Revoke consist only of string/uint fields. Independent canonical
    # fingerprint oracle has no guessed enum/message conversion in this path.
    payload = q["execute"][op]
    message_name = "ConfirmEnhancementGrantRequest" if op == "confirm_enhancement_grant" else "RevokeEnhancementGrantRequest"
    canonical = protocol.canonical_mutation(message_name, payload)
    need(all(type(v) in (str, int) for v in payload.values()) and
         ref["payload_fingerprint"] == "sha256:" + sha(go_json(canonical, sort=True)), "mutation_canonical_payload_fingerprint")


def validate_wire(records, protocol, arm_start, arm_end):
    need(isinstance(records, list), "wire_records_required")
    result, ids, previous_completion = [], set(), arm_start // 1000000
    allowed = {"actual157": "read_enhancement_grant_choices", "actual158": "preview_enhancement_grant",
               "actual159": "confirm_enhancement_grant", "actual162": "read_runtime_enhancement_target_cache",
               "cleanup_actual160_revoke": "revoke_enhancement_grant"}
    for record in records:
        label = record["label"]
        need(label in allowed, "unexpected_wire_operation")
        q = protocol.decode("RequestEnvelope", b64(record["request"]))
        a = protocol.decode("ResponseEnvelope", b64(record["response"]))
        need(q.get("protocol_version") == a.get("protocol_version") == 1 and
             q.get("schema_fingerprint") == a.get("schema_fingerprint") == protocol.fingerprint, "wire_protocol_schema")
        need(isinstance(q.get("request_id"), str) and q["request_id"] == a.get("request_id") and q["request_id"] not in ids, "wire_unique_request_correlation")
        ids.add(q["request_id"])
        need("error" not in a and set(q.get("execute", {})) == set(a.get("execute", {})) == {allowed[label]}, "wire_exact_op_result_no_error")
        need(arm_start // 1000000 <= a.get("completed_unix_ms", 0) <= arm_end // 1000000 and
             previous_completion <= a["completed_unix_ms"] <= q.get("deadline_unix_ms", 0), "wire_actual_arm_completion_deadline")
        previous_completion = a["completed_unix_ms"]
        payload = a["execute"][allowed[label]]
        if label in ("actual159", "cleanup_actual160_revoke"):
            mutation(q, payload, allowed[label], protocol)
        else:
            need("mutation_ref" not in q, "readonly_no_mutation_ref")
        result.append((label, q, a, payload, record["response"]))
    return result


def single(wire_rows, label):
    matches = [r for r in wire_rows if r[0] == label]
    need(len(matches) == 1, "grant_single_actual_operation")
    return matches[0]


def validate_grant(arm, wire_rows):
    labels = [w[0] for w in wire_rows]
    need(labels[:3] == ["actual157", "actual158", "actual159"] and labels[-1:] == ["cleanup_actual160_revoke"] and
         all(label == "actual162" for label in labels[3:-1]), "actual_grant_read_revoke_serial_order")
    q157, choices = single(wire_rows, "actual157")[1], single(wire_rows, "actual157")[3]
    q158, review = single(wire_rows, "actual158")[1], single(wire_rows, "actual158")[3]["review"]
    q159, confirmed = single(wire_rows, "actual159")[1], single(wire_rows, "actual159")[3]["result"]
    q160, revoked = single(wire_rows, "cleanup_actual160_revoke")[1], single(wire_rows, "cleanup_actual160_revoke")[3]["result"]
    request = q157["execute"]["read_enhancement_grant_choices"]
    need(request["kind"] == choices["kind"] == 2 and request["limit"] == 128 and
         request.get("offset", 0) == 0 and choices["next_offset"] == choices["total_choices"] == len(choices.get("rules", [])), "actual157_complete_RULE_choices")
    rules = [r for r in choices["rules"] if r["kind"] == "Match" and r["original_adapter"] == "Review"]
    need(len(rules) == 1 and len(choices["rules"]) == 1, "single_actual_MATCH_no_business_exception")
    rule = rules[0]
    need(rule["descriptor_known"] is True and rule["adapter_is_group"] is True and not rule.get("disabled", False) and
         rule["rule_space"] == "main" and rule["adapter_kind"] == "Selector", "actual157_MATCH_native_descriptor")
    req = q158["execute"]["preview_enhancement_grant"]
    need(set(req) == {"profile_id", "expected_state_version", "expected_configuration_revision", "catalog_identity_sha256", "permissions", "rule"} and
         req["rule"] == {"binding_ordinal": rule.get("binding_ordinal", 0)}, "actual158_explicit_RULE_not_global")
    need(req["profile_id"] == request["profile_id"] == choices["profile_id"] == review["profile_id"] == confirmed["profile_id"] == revoked["profile_id"] and
         req["expected_state_version"] == choices["source_state_version"] == request["expected_state_version"] and
         req["expected_configuration_revision"] == choices["configuration_revision"] == request["expected_configuration_revision"] == review["configuration_revision"] and
         req["catalog_identity_sha256"] == choices["catalog_identity_sha256"], "grant_profile_configuration_state_catalog_join")
    validate_permissions(req["permissions"])
    validate_permissions(review["permissions"])
    need(set(review["scope"]) == {"rule"}, "grant_exact_rule_scope")
    scope = review["scope"]["rule"]
    # The frozen fair20 contract grants a MATCH selector, not a RULE-SET.
    # A newly decodable provider proof cannot widen that reviewed scope.
    need(not scope.get("rule_provider_semantic_sha256"), "grant_MATCH_has_no_rule_provider")
    for key in ("rule_space", "rule_fingerprint", "kind", "original_adapter"):
        need(scope[key] == rule[key], "grant_actual_scope_rule_join")
    need(scope.get("binding_ordinal", 0) == rule.get("binding_ordinal", 0) and scope.get("value", "") == "" and
         scope["original_adapter_type"] == "group" and scope["original_group"]["name"] == "Review", "grant_actual_scope_ordinal_group")
    confirm = q159["execute"]["confirm_enhancement_grant"]
    need(confirm == {"profile_id": review["profile_id"], "review_id": review["review_id"], "review_sha256": review["review_sha256"],
                     "expected_collection_revision": review["collection_revision"], "expected_slot_revision": review["slot_revision"]}, "actual159_reference_only_review_CAS")
    need(q159["mutation_ref"]["created_unix_ms"] < review["valid_until_unix_ms"] and confirmed["desired_state"] == "active", "review_valid_at_confirm")
    revoke = q160["execute"]["revoke_enhancement_grant"]
    need(revoke["record_id"] == confirmed["record_id"] == revoked["record_id"] and
         revoke["profile_id"] == confirmed["profile_id"] and
         revoke["expected_record_revision"] == confirmed["revision"] and
         revoke["expected_record_sha256"] == confirmed["record_sha256"] == revoked["record_sha256"] and
         revoke["expected_slot_revision"] == confirmed["slot_revision"] and revoked["desired_state"] == "revoked" and
         revoked["revision"] > confirmed["revision"], "cleanup160_exact_original_record_CAS")
    need(q160["mutation_ref"]["created_unix_ms"] >= max(r["finished_unix_ns"] for r in arm["Rows"]) // 1000000, "cleanup160_after_business")
    return dict(choices=choices, review=review, record=confirmed, expected_owner=request["expected_owner_epoch"],
                expected_artifact=request["expected_artifact_sha256"], wire=wire_rows)


def publication(binding):
    p = binding["Publication"]
    return {"owner_epoch": p["OwnerEpoch"], "artifact_sha256": p["ArtifactSHA256"], "native_epoch": p["NativeEpoch"],
            "rule_revision": p["RuleRevision"], "proxy_revision": p["ProxyRevision"]}


def network_id(content_sha):
    # Exact runtimeRankNetworkContext HOST fixture inputs, not radio evidence.
    return "network:" + sha("\0".join(("network-context-v2", content_sha, "7", "3", "wifi", "false", "true", "false", "2", "1")))[:32]


def validate_binding(binding, grant, arm, row):
    review, record = grant["review"], grant["record"]
    need(binding["ProfileID"] == record["profile_id"] and binding["RecordID"] == record["record_id"] and
         binding["RecordRevision"] == record["revision"] and binding["RecordSHA256"] == record["record_sha256"] and
         binding["ScopeSHA256"] == review["scope_sha256"] and binding["ConfigurationRevision"] == review["configuration_revision"] and
         binding["CatalogIdentitySHA256"] == grant["choices"]["catalog_identity_sha256"] and
         binding["SlotRevision"] == record["slot_revision"], "native_binding_record_scope_config_catalog_join")
    validate_permissions(binding["Permissions"])
    actual_rule = binding["Scope"]["rule"]
    expected_rule = review["scope"]["rule"]
    need(binding["Scope"]["kind"] == "rule" and set(binding["Scope"]) == {"kind", "rule"} and
         all(actual_rule.get(k, 0 if k == "binding_ordinal" else "") == expected_rule.get(k, 0 if k == "binding_ordinal" else "")
             for k in ("rule_space", "binding_ordinal", "rule_fingerprint", "kind", "value", "original_adapter_type", "original_adapter", "original_adapter_sha256", "rule_provider_semantic_sha256")) and
         actual_rule["original_group"] == expected_rule["original_group"], "native_binding_exact_reviewed_scope")
    p = publication(binding)
    need(p["owner_epoch"] == grant["expected_owner"] == "rm1:" + sha(arm["PairID"] + "/" + arm["Arm"])[:32] + ":1" and
         p["artifact_sha256"] == grant["expected_artifact"] == "sha256:" + arm["EngineYAMLSHA"] and
         p["native_epoch"] > 0, "wrong_owner_or_artifact")
    for key in ("rule_revision", "proxy_revision"):
        digest(p[key], "native_publication_revision")
    need(binding["ProfileContentSHA256"] == "sha256:" + arm["OriginalYAMLSHA"], "native_original_profile_content")
    issued, expiry = binding["IssuedAtUnixMS"], binding["ValidUntilUnixMS"]
    need(expiry - issued == 30000 and issued <= row["started_unix_ns"] // 1000000 < expiry and
         row["finished_unix_ns"] // 1000000 < expiry, "stale_grant_source_lease")
    matching = [c for c in arm["Captures"] if c["CaptureID"] == binding["CaptureID"]]
    need(len(matching) == 1 and all(matching[0].get(k) == binding.get(k) for k in matching[0] if k != "SourceStateVersion"), "actual_capture_native_binding_join")
    state = matching[0]["SourceStateVersion"]
    committed_state = single(grant["wire"], "actual159")[3]["mutation"]["state_version"]
    need(state["lineage"] == committed_state["lineage"] == grant["choices"]["source_state_version"]["lineage"] and
         state["generation"] >= committed_state["generation"], "native_capture_actual_confirmed_lineage_generation")
    revoke = single(grant["wire"], "cleanup_actual160_revoke")[1]["execute"]["revoke_enhancement_grant"]
    need(revoke["expected_collection_revision"] == binding["CollectionRevision"], "cleanup_original_collection_CAS")
    return p


def validate_native_metadata(row, pair_id, scope=None, published=None):
    identity = target_identity(pair_id, row["cell"]["target"])
    need(row["actual_target_identity"] == identity, "actual_domain_port_protocol_family")
    meta = row["native_metadata"]
    need(meta["host"] == identity["value"] and meta["destinationPort"] == str(identity["port"]) and
         meta["network"] == "tcp" and meta["type"] == "Inner" and meta["sourceIP"] == "127.0.0.1" and
         meta["sourcePort"] == str(34000 + row["cell"]["ordinal"]) and
         row["source_port_kind"] == "synthetic_inner_ingress_not_application_socket", "native_actual_target_inner_window_not_application_socket")
    need(meta["routeOriginalAdapter"] == "Review" and meta["routeRuleSpace"] == "main" and
         meta["routeRuleIndexKnown"] is True and meta.get("routeRuleIndex", 0) == 0 and
         meta["routeTargetHostSource"] == "explicit" and meta["routeTargetHostConfidence"] == "observed", "native_original_actual_MATCH")
    digest(meta["routeRuleFingerprint"], "native_actual_rule_fingerprint")
    if scope is not None:
        need(meta["routeRuleFingerprint"] == scope["rule_fingerprint"], "native_actual_reviewed_rule")
    if published is not None:
        need(meta["routeAuthorityEpoch"] == published["native_epoch"] and
             meta["routeAuthorityRuleRevision"] == published["rule_revision"] and
             meta["routeAuthorityProxyRevision"] == published["proxy_revision"], "native_metadata_publication_join")


def selection(value, capital=False):
    names = (("RankBasis", "rank_basis"), ("ActualAttemptLane", "actual_attempt_lane"),
             ("SelectedCandidateIdentity", "selected_candidate_identity"), ("ComparisonIdentitySHA256", "comparison_identity_sha256"),
             ("TrialIdentitySHA256", "trial_identity_sha256"))
    return {small: value.get(big if capital else small, "") for big, small in names}


def validate_cache_pages(row, arm, grant, protocol, raw_history):
    pages = row["typed162_response_envelopes"]
    need(isinstance(pages, list) and 1 <= len(pages) <= 128, "actual_typed162_pages_required")
    wires = [w for w in grant["wire"] if w[0] == "actual162"]
    decoded, used, offset, seen_entries = [], set(), 0, set()
    frozen = None
    for index, raw in enumerate(pages):
        matches = [w for w in wires if w[4] == raw]
        need(len(matches) == 1 and raw not in used, "typed162_exact_request_response_join")
        used.add(raw)
        _, q, a, page, _ = matches[0]
        request = q["execute"]["read_runtime_enhancement_target_cache"]
        if index == 0:
            need(request == {"first": {"profile_id": grant["record"]["profile_id"], "target": row["actual_target_identity"], "page_size": 2}}, "typed162_exact_first_target")
        else:
            need(request == {"page_token": decoded[-1]["next_page_token"]}, "typed162_exact_continuation_token")
        fence = tuple(go_json(page.get(k)) for k in ("profile_id", "source_state_version", "cache_revision", "read_revision", "snapshot_id", "snapshot_unix_ms", "total_entries", "selected_target"))
        if frozen is None:
            frozen = fence
        need(fence == frozen and page["profile_id"] == grant["record"]["profile_id"] and
             page["selected_target"] == row["actual_target_identity"] and page.get("offset", 0) == offset, "typed162_frozen_source_target_offsets")
        need(isinstance(page["snapshot_id"], str) and bool(page["snapshot_id"]) and
             row["finished_unix_ns"] // 1000000 <= page["snapshot_unix_ms"] <= a["completed_unix_ms"], "typed162_actual_snapshot_time")
        entries = page.get("entries", [])
        need(page.get("next_offset", 0) == offset + len(entries), "typed162_no_hidden_or_dropped_entries")
        for entry in entries:
            need(entry["id"] not in seen_entries, "typed162_duplicate_entry")
            seen_entries.add(entry["id"])
        offset += len(entries)
        if index + 1 == len(pages):
            need(page.get("complete", False) is True and not page.get("next_page_token") and offset == page.get("total_entries", 0), "typed162_terminal_frozen_page")
        else:
            need(not page.get("complete", False) and bool(page.get("next_page_token")), "typed162_nonterminal_page")
        decoded.append(page)
    all_entries = [e for p in decoded for e in p.get("entries", [])]
    need(len(all_entries) == 1, "typed162_single_same_target_record_required")
    entry = all_entries[0]
    record, review = grant["record"], grant["review"]
    need(entry["record_id"] == record["record_id"] and entry["target"] == row["actual_target_identity"], "typed162_same_record_target")
    bindings = [o["source_binding"] for o in row["actual_scoped_native_outcomes"]]
    need(bool(bindings), "native_scoped_source_binding_required")
    binding = bindings[-1]
    pub = validate_binding(binding, grant, arm, row)
    captured = next(c for c in arm["Captures"] if c["CaptureID"] == binding["CaptureID"])["SourceStateVersion"]
    need(decoded[-1]["source_state_version"]["lineage"] == captured["lineage"] and
         decoded[-1]["source_state_version"]["generation"] >= captured["generation"], "typed162_actual_current_capture_state_join")
    source = entry["source"]
    expected_source = {"configuration_revision": review["configuration_revision"], "catalog_identity_sha256": binding["CatalogIdentitySHA256"],
                       "record_sha256": record["record_sha256"], "scope_sha256": review["scope_sha256"], "rule_space": "main",
                       "binding_ordinal": review["scope"]["rule"].get("binding_ordinal", 0),
                       "rule_fingerprint": review["scope"]["rule"]["rule_fingerprint"], "original_adapter": "Review",
                       "network_context_id": network_id(binding["ProfileContentSHA256"]), "dns_context_id": "dns-network-v1:7:3:dns:2", "publication": pub}
    need(all(source.get(k, 0 if k == "binding_ordinal" else None) == v for k, v in expected_source.items()) and
         set(source) <= set(expected_source), "typed162_full_source_network_DNS_join")
    observed, expiry = entry["observed_at_unix_ms"], entry["valid_until_unix_ms"]
    need(0 < expiry - observed <= 300000 and observed <= decoded[-1]["snapshot_unix_ms"] < expiry, "typed162_original_evidence_expiry")
    paths = entry.get("paths", [])
    need(1 <= len(paths) <= 3 and all(1 <= p["retained_event_count"] <= 16 for p in paths), "bounded_target_path_retention")
    current = entry["transfer"]["current"]
    need(current.get("source_current") is True and current.get("permission_current") is True and
         type(current.get("receipt_custody_current")) is bool, "normal_adoption_live_source_permission_not_trial_custody")
    need(observed <= current["observed_at_unix_ms"] <= decoded[-1]["snapshot_unix_ms"] + 1, "normal_adoption_current_time")
    adoptions = entry["transfer"].get("adoptions", [])
    need(1 <= len(adoptions) <= 16, "actual_normal_adoptions_required")
    indexed = {}
    for adoption in adoptions:
        key = (adoption["attempt_id"], adoption["stage"])
        need(key not in indexed and key in raw_history, "normal_adoption_not_invented_or_duplicate")
        raw = raw_history[key]
        need(raw["target"]["identity"] == entry["target"], "normal_adoption_exact_historical_target")
        old_binding = raw["source_binding"]
        need(old_binding["RecordID"] == entry["record_id"] and old_binding["RecordRevision"] == record["revision"] and
             old_binding["RecordSHA256"] == source["record_sha256"] and old_binding["ScopeSHA256"] == source["scope_sha256"] and
             old_binding["ConfigurationRevision"] == source["configuration_revision"] and
             old_binding["CatalogIdentitySHA256"] == source["catalog_identity_sha256"] and
             publication(old_binding) == source["publication"] and
             network_id(old_binding["ProfileContentSHA256"]) == source["network_context_id"], "normal_adoption_exact_historical_source")
        need(adoption["candidate_identity"] == raw["candidate"] and adoption.get("adapter_chain", []) == (raw["chain"] or []) and
             adoption.get("upload_bytes", 0) == raw["up"] and adoption.get("download_bytes", 0) == raw["down"] and
             selection(adoption["selection"]) == selection(raw["selection"], True), "normal_adoption_exact_actual_native_join")
        if raw["observed_unix_ns"]:
            need(adoption["observed_at_unix_ms"] == raw["observed_unix_ns"] // 1000000, "normal_adoption_exact_closed_time")
        need(adoption["observed_at_unix_ms"] <= decoded[-1]["snapshot_unix_ms"] and adoption["observed_at_unix_ms"] < expiry, "normal_adoption_not_future_or_expired")
        indexed[key] = adoption
    for raw in row["actual_scoped_native_outcomes"]:
        if raw["kind"] in ("adapter_error", "transport_closed"):
            need((raw["attempt_id"], raw["kind"]) in indexed, "normal_adoption_current_request_retained")
    return used


def validate_scoped(arm, pair, protocol):
    wire_rows = validate_wire(arm["Wire"], protocol, arm["StartedUnixNS"], arm["FinishedUnixNS"])
    grant = validate_grant(arm, wire_rows)
    history, seen_attempts, used_pages, target_rows = {}, set(), set(), {}
    stable_publication = None
    for row in arm["Rows"]:
        outcomes = row["actual_scoped_native_outcomes"]
        need(isinstance(outcomes, list) and 2 <= len(outcomes) <= 16, "actual_scoped_outcomes_bounded")
        row_ids, error_ids, closed = set(), set(), []
        for raw in outcomes:
            need(raw["kind"] in ("adapter_error", "adapter_return", "target_tcp_connected", "transport_opened", "transport_progress", "transport_closed"), "actual_native_stage_known")
            need(type(raw["accepted"]) is int and raw["accepted"] == 1 and type(raw["ignored"]) is int and
                 raw["ignored"] == 0 and not raw.get("failed_source_ingestion"), "actual_native_current_ingestion")
            need(raw["target"]["identity"] == row["actual_target_identity"] and raw["target"]["source"] == "explicit" and
                 raw["target"]["confidence"] == "observed" and raw["rule_fingerprint"] == grant["review"]["scope"]["rule"]["rule_fingerprint"], "actual_native_target_rule_source")
            pub = validate_binding(raw["source_binding"], grant, arm, row)
            roots = raw["source_binding"]["Roots"]
            need(len(roots) == 2 and {root["Name"] for root in roots} == {"DIRECT", "Review"}, "native_exact_original_roots")
            by_name = {root["Name"]: root for root in roots}
            candidate_prefix = by_name["Review"]["RuntimeIdentity"] + "/"
            direct_candidate = candidate_prefix + by_name["DIRECT"]["RuntimeIdentity"]
            need(raw["candidate"].startswith(candidate_prefix) and raw["candidate"] != candidate_prefix and
                 by_name["DIRECT"]["Kind"] == "Direct" and by_name["Review"]["Kind"] == "Selector", "native_candidate_original_group_identity")
            if raw["chain"]:
                need((raw["candidate"] == direct_candidate) == (raw["chain"] == ["DIRECT", "Review"]), "native_candidate_actual_root_chain")
            if raw["kind"] == "adapter_error":
                need(raw["candidate"] != direct_candidate, "cold_failure_actual_original_proxy_not_DIRECT")
            if stable_publication is None:
                stable_publication = pub
            need(pub == stable_publication, "same_actual_publication_no_global_flip")
            row_ids.add(raw["attempt_id"])
            if raw["kind"] == "adapter_error":
                need(raw["attempt_id"] not in error_ids and raw["up"] == raw["down"] == 0 and not raw["chain"], "prebusiness_failure_zero_business")
                failed_selection = selection(raw["selection"], True)
                need(failed_selection["rank_basis"] == "original_rule_preferred" and failed_selection["actual_attempt_lane"] == "rank_selected" and
                     failed_selection["selected_candidate_identity"] == raw["candidate"], "cold_failure_actual_original_selected_lane")
                error_ids.add(raw["attempt_id"])
            if raw["kind"] == "transport_closed":
                need(row["started_unix_ns"] <= raw["started_unix_ns"] <= raw["observed_unix_ns"] <= row["finished_unix_ns"] and
                     raw["up"] > 0 and raw["down"] >= row["body_bytes"], "actual_native_live_close_window_bytes")
                closed.append(raw)
            if raw["kind"] in ("adapter_error", "transport_closed"):
                key = (raw["attempt_id"], raw["kind"])
                need(key not in history, "actual_native_no_attempt_stage_replay")
                history[key] = raw
        need(not row_ids & seen_attempts and 1 <= len(row_ids) <= 3 and len(closed) == 1 and
             row["failed_native_attempts"] == len(error_ids), "actual_new_request_attempts_count")
        seen_attempts.update(row_ids)
        validate_native_metadata(row, arm["PairID"], grant["review"]["scope"]["rule"], stable_publication)
        winner = closed[0]
        chain = ["DIRECT", "Review"] if row["cell"]["target"] == "A" else ["controlled-proxy", "Review"]
        need(winner["chain"] == chain, "native_chain_source_actual_egress")
        facts = selection(winner["selection"], True)
        need(not facts["trial_identity_sha256"] and not facts["comparison_identity_sha256"], "normal_not_forced_comparison_or_trial")
        if row["cell"]["target"] == "A":
            if row["cell"]["phase"] == "cold":
                need(len(row_ids) == 2 and len(error_ids) == 1 and facts["actual_attempt_lane"] == "ordered_prebusiness_fallback" and
                     facts["rank_basis"] == "original_rule_preferred", "cold_original_proxy_failure_DIRECT_fallback")
            else:
                need(len(row_ids) == 1 and not error_ids and facts["actual_attempt_lane"] == "rank_selected" and
                     facts["rank_basis"] == "highest_weighted_score" and facts["selected_candidate_identity"] == winner["candidate"], "warm_own_DIRECT_normal_rank_selected")
        else:
            need(len(row_ids) == 1 and not error_ids and facts["actual_attempt_lane"] == "rank_selected" and
                 facts["selected_candidate_identity"] == winner["candidate"] and
                 all(raw["candidate"] == winner["candidate"] for raw in outcomes), "target_B_stable_proxy_no_new_failure")
        target_rows[row["cell"]["target"], row["cell"]["phase"]] = row
        used_pages |= validate_cache_pages(row, arm, grant, protocol, history)
    need(used_pages == {w[4] for w in wire_rows if w[0] == "actual162"}, "no_unassociated_extra_cache_page")
    for target in {r["cell"]["target"] for r in arm["Rows"]}:
        cold, warm = target_rows[target, "cold"], target_rows[target, "warm"]
        if target == "A":
            need(warm["failed_native_attempts"] < cold["failed_native_attempts"], "warm_strict_failed_attempt_improvement")
    proxies_used = {r["candidate"] for row in arm["Rows"] for r in row["actual_scoped_native_outcomes"]
                    if r["kind"] == "adapter_error" or r["chain"] == ["controlled-proxy", "Review"]}
    need(len(proxies_used) == 1, "same_original_proxy_identity_no_cross_target_global_flip")
    # Denied CONNECTs have no business requestID. This is an explicit isolated
    # serial-arm/window association, NEVER legacy/scoped attemptID equivalence.
    business_proxy = [p for p in arm["ProxyReceipts"] or [] if p["scope"] == "business"]
    for target in ("A", "B"):
        rows = [r for r in arm["Rows"] if r["cell"]["target"] == target]
        if not rows:
            continue
        authority = urlsplit(rows[0]["actual_target_url"]).netloc
        receipts = [p for p in business_proxy if p["authority"] == authority]
        need(len(receipts) == (1 if target == "A" else 2) and
             all(p["outcome"] == ("denied_before_connect" if target == "A" else "connected") for p in receipts), "actual_serial_proxy_receipt_count_no_hidden_warm_proxy")
        if target == "A":
            need(all(not p.get("outbound_local") and not p.get("outbound_remote") and
                     socket(p["observed_client"])[0] == "198.51.100.20" for p in receipts), "prebusiness_CONNECT_denial_actual_zero_upstream")
    return grant


def validate_baseline(arm):
    need(not arm["Wire"] and not arm["Captures"], "baseline_no_scoped_wire_capture")
    before, after = arm["BaselineGrantsBefore"], arm["BaselineGrantsAfter"]
    need(before["Slots"] in (None, []) and after["Slots"] in (None, []) and before["ProfileID"] and
         before["ProfileID"] == after["ProfileID"] and before["ConfigurationRevision"] == after["ConfigurationRevision"] and
         before["CollectionRevision"] == after["CollectionRevision"] and before["SlotRevisions"] in ({}, None) and after["SlotRevisions"] in ({}, None), "baseline_actual_zero_grants_before_after")
    digest(before["ConfigurationRevision"], "baseline_configuration_identity")
    seen = set()
    for row in arm["Rows"]:
        if row["cell"]["target"] == "B":
            need(row["complete"] is True and row["failed_native_attempts"] == 0, "baseline_normal_B_no_new_failures")
        need(not row["actual_scoped_native_outcomes"] and not row["typed162_response_envelopes"], "baseline_no_scoped_learning")
        events = row["actual_legacy_native_events"]
        need(isinstance(events, list) and 1 <= len(events) <= 40, "baseline_actual_native_events")
        terminal = [e for e in events if e.get("disposition") in ("failed", "winner")]
        failures = [e for e in terminal if e.get("dial_outcome") == "failed" and e.get("disposition") == "failed"]
        need(len({e["attempt_id"] for e in terminal}) == len(terminal) and
             len(failures) == row["failed_native_attempts"] <= 10 and not {e["attempt_id"] for e in terminal} & seen, "baseline_actual_terminal_attempt_count")
        seen.update(e["attempt_id"] for e in terminal)
        for event in events:
            need(event["host"] == row["actual_target_identity"]["value"] and event["destination_port"] == row["actual_target_identity"]["port"] and
                 event["rule_fingerprint"] == row["native_metadata"]["routeRuleFingerprint"] and event["original_adapter"] == "Review", "baseline_native_actual_target_rule")
        for event in terminal:
            need(row["started_unix_ns"] <= event["started_unix_ns"] <= event["ended_unix_ns"] <= row["finished_unix_ns"], "baseline_actual_attempt_window")
        if row["complete"]:
            winner = [e for e in terminal if e.get("disposition") == "winner"]
            chain = ["DIRECT", "Review"] if row["source_confirmed_egress"] == "DIRECT" else ["controlled-proxy", "Review"]
            need(len(winner) == 1 and winner[0]["adapter_chain"] == chain, "baseline_native_winner_source_join")
        else:
            need(bool(failures) and all(e.get("failure_kind") == "proxy_connect_rejected" for e in failures) and
                 not any(s["response"]["request_id"] == row["cell"]["request_id"] for s in arm["SourceReceipts"]), "baseline_actual_failures_retained_zero_origin")


def validate_health(arm, pair):
    if arm["Arm"] != "native_fallback":
        need(not arm["NativeHealth"] and not arm["NativeGroupState"], "nonfallback_no_borrowed_health")
        return
    need(set(arm["NativeHealth"]) == {"controlled-proxy", "DIRECT"}, "native_fallback_actual_both_health")
    for delay in arm["NativeHealth"].values():
        integer(delay, "native_health_delay", 0, 5000)
    state = json_bytes(b64(arm["NativeGroupState"]))
    need(state["type"] == "Fallback" and state["now"] == "controlled-proxy" and
         state["all"] == ["controlled-proxy", "DIRECT"], "native_fallback_actual_common_health_selection")
    receipts = [s for s in arm["SourceReceipts"] if s["response"]["scope"] == "health_check"]
    # Native fallback also runs its own common-health HEAD checks during
    # startup/retries. Retain every one; do not pretend only the two explicit
    # URLTest calls exist, nor count extra health as business/learning.
    need(len(receipts) >= 2 and {s["response"]["egress"] for s in receipts} == {"DIRECT", "CONTROLLED_PROXY"}, "native_fallback_independent_health_origin_receipts")
    for receipt in receipts:
        r = receipt["response"]
        need(receipt["method"] == "HEAD" and re.fullmatch(r"health-[0-9a-f]{32}", r["request_id"]), "native_health_HEAD_not_business")
        response_contract(r, arm["PairID"], r["request_id"], "health", "health_check", r["egress"])
        if r["egress"] == "CONTROLLED_PROXY":
            join_proxy(r, urlsplit(pair["expected_manifest"]["native_health_url"]).netloc, "business", arm["ProxyReceipts"])


def validate_cleanup(arm):
    cleanup = arm["Cleanup"]
    resources = cleanup["lab_resources"]
    need(cleanup["owned_connection_count_known"] is True and resources["close_requested"] is True and
         resources["close_completed"] is True and type(resources["active_connections"]) is int and
         resources["active_connections"] == 0 and cleanup["exact_scoped_revoke_clear"] is True and
         cleanup["errors"] in (None, []) and cleanup["physical_TUN"] is False, "cleanup_actual_known_zero_closed")
    integer(cleanup["elapsed_ms"], "cleanup_5000ms_budget", 0, 5000)
    for name in ("BeforeCost", "AfterCost"):
        cost = arm[name]
        integer(cost["fd_count"], "resource_fd_count", 1, 4096)
        status, procstat = cost["proc_status"], cost["proc_stat"]
        need(isinstance(status, str) and isinstance(procstat, str) and re.search(r"^VmRSS:\s+\d+ kB$", status, re.M) and
             re.search(r"^Threads:\s+\d+$", status, re.M) and len(procstat.split()) >= 24, "resource_actual_CPU_RSS_FD_threads")
        need(datetime.fromisoformat(cost["observed_at"].replace("Z", "+00:00")).utcoffset() is not None, "resource_observation_time")


def validate_arm(arm, pair, arm_dir, protocol):
    need(arm["Scenario"] == pair["scenario"] and arm["Block"] == pair["block"] and arm["Arm"] in ARMS and
         arm["PairID"] == pair["stable_fixture_plan"]["pair_id"] and arm["ContractSHA"] == V1_SHA and
         arm["ExtensionSHA"] == V2_SHA and arm["EvidenceLevel"] == EVIDENCE and arm["Fatal"] is False, "arm_exact_contract_identity_no_fatal")
    actual_path = arm_dir / "actual-manifest.json"
    actual_raw = actual_path.read_bytes()
    need(sha(actual_raw) == pair["actual_manifest_sha256"] == arm["PairManifestSHA"] and
         json_bytes(actual_raw) == arm["ActualManifest"] == pair["expected_manifest"], "actual_child_manifest_raw_hash_full_pair_join")
    source = (arm_dir / "source.yaml").read_bytes()
    engine = (arm_dir / "exact-engine.yaml").read_bytes()
    need(source == expected_yaml(pair, arm["Arm"] == "native_fallback").encode() and
         pair["original_yaml"] == expected_yaml(pair) and arm["OriginalYAMLSHA"] == pair["original_yaml_sha256"] and
         sha(engine) == arm["EngineYAMLSHA"], "exact_actual_source_engine_yaml_bytes")
    if arm["Arm"] != "native_fallback":
        need(sha(source) == arm["OriginalYAMLSHA"], "scoped_original_byte_identical")
    start = integer(arm["StartedUnixNS"], "arm_started", 1)
    end = integer(arm["FinishedUnixNS"], "arm_finished", start)
    need(end - start <= 180000 * 1000000 and re.fullmatch(r"net:\[[0-9]+\]", arm["ActualNamespace"]), "arm_actual_budget_namespace")
    rows = arm["Rows"]
    need([r["cell"] for r in rows] == pair["requests"][arm["Arm"]], "all_failed_invalid_scheduled_cells_retained")
    previous = start
    for row in rows:
        need(row["calibration_valid"] is True and row["started"] is True and type(row["complete"]) is bool and
             row["actual_manifest_sha256"] == arm["PairManifestSHA"], "every_scheduled_sample_valid_started_same_manifest")
        started = integer(row["started_unix_ns"], "request_started", previous)
        finished = integer(row["finished_unix_ns"], "request_finished", started, end)
        elapsed = integer(row["elapsed_ms"], "request_elapsed_integer", 0, 15000)
        integer(row["failed_native_attempts"], "request_failed_attempts_integer", 0, 10)
        need(finished - started <= 15000 * 1000000 and abs(elapsed - (finished - started) // 1000000) <= 1, "request_actual_serial_15000ms_deadline")
        previous = finished
        validate_native_metadata(row, arm["PairID"])
        if row["complete"]:
            validate_body(row, pair, arm["SourceReceipts"], arm["ProxyReceipts"] or [])
        else:
            need(isinstance(row["failure"], str) and bool(row["failure"]), "failure_reason_not_dropped")
        if arm["Arm"] == "scoped_netpilot":
            need(row["complete"] and row["source_confirmed_egress"] == ("DIRECT" if row["cell"]["target"] == "A" else "CONTROLLED_PROXY"), "scoped_100_percent_expected_egress")
    scheduled = {r["cell"]["request_id"] for r in rows}
    business_sources = [s for s in arm["SourceReceipts"] if s["response"]["scope"] == "business"]
    need(all(s["response"]["request_id"] in scheduled for s in business_sources) and
         len(business_sources) == sum(r["complete"] for r in rows), "no_extra_business_learning_replay_or_dropped_receipt")
    # Independent layers are kept callable: a missing calibration field cannot
    # be silently replaced by the producer's passed/condition_confirmed flag.
    validate_calibration(arm, pair)
    validate_health(arm, pair)
    validate_cleanup(arm)
    if arm["Arm"] == "scoped_netpilot":
        validate_scoped(arm, pair, protocol)
    else:
        validate_baseline(arm)


def source_manifest_hash(files):
    # The runner sorts pathlib Paths (components), not raw path strings.
    # Require that exact retained order and hash the original list bytes.
    need(files == sorted(files, key=lambda x: Path(x["path"])), "source_manifest_actual_Path_component_order")
    return sha(go_json(files, sort=True))


def validate_preflight(run_dir, repo, arms):
    """The runner must retain this before/after source + actual binary receipt.

    A source SHA pasted into each row is not this preflight.  Source files are
    relative to repo; test_binary is an actual retained binary (absolute or
    run-dir-relative).  No current working tree hash is silently refreshed.
    """
    p = read_json(run_dir / "source-preflight.json")
    need(type(p["schema_version"]) is int and p["schema_version"] == 1 and p["go_version"] == "go1.25.5" and p["goos"] == "linux" and
         p["compile_excluded"] is True and p["mode"] == "full" and type(p["run_exit"]) is int and p["run_exit"] == 0, "actual_source_binary_toolchain_preflight")
    files = p["source_files"]
    need(isinstance(files, list) and len(files) >= 4 and len({x["path"] for x in files}) == len(files), "source_manifest_unique_actual_files")
    # Independently enumerate the actual runner's complete regular-file input
    # set, including embedded fixtures/CA assets, not just .go or four selected
    # hashes. Never recurse through repository tmp's historical receipts.
    required = {"go.mod", "go.sum"}
    for directory in ("cmd", "internal", "mobile", "third_party/mihomo", "contracts/netpilot/v1", "fixtures", "scripts"):
        for path in (repo / directory).rglob("*"):
            if "__pycache__" in path.parts or path.suffix in (".pyc", ".pyo"):
                continue
            need(not path.is_symlink(), "source_symlink_requires_explicit_audit")
            if path.is_file():
                required.add(path.relative_to(repo).as_posix())
    need(required == {x["path"] for x in files}, "source_manifest_complete_actual_inputs")
    for entry in files:
        path = (repo / entry["path"]).resolve()
        need(path.is_relative_to(repo.resolve()) and path.is_file() and sha(path.read_bytes()) == entry["sha256"], "source_actual_frozen_file_bytes")
    manifest_hash = source_manifest_hash(files)
    need(p["source_before_sha256"] == p["source_after_sha256"] == manifest_hash, "source_before_after_frozen_manifest")
    binary_path = Path(p["test_binary"])
    if not binary_path.is_absolute():
        binary_path = run_dir / binary_path
    need(binary_path.is_file() and sha(binary_path.read_bytes()) == p["binary_sha256"], "actual_retained_test_binary_hash")
    b = read_json(run_dir / "binary-identity.json")
    need(b["sha256"] == p["binary_sha256"] and b["compile_excluded"] is True, "binary_actual_driver_preflight_join")
    first, last = min(a["StartedUnixNS"] for a in arms), max(a["FinishedUnixNS"] for a in arms)
    need(p["compile_finished_unix_ns"] <= p["run_started_unix_ns"] <= first <= last <= p["run_finished_unix_ns"] and
         p["run_finished_unix_ns"] - p["run_started_unix_ns"] <= 14400000 * 1000000, "full_run_actual_budget_compile_excluded")
    need(re.fullmatch(r"net:\[[0-9]+\]", p["parent_namespace"]) and all(a["ActualNamespace"] != p["parent_namespace"] for a in arms), "all_children_actual_separate_parent_namespace")
    # Sequential namespace inode reuse is legitimate after an earlier child
    # exits.  Do not invent unique-inode proof; runner's actual per-child PID,
    # clone command and before/after namespace address snapshot are required.
    children = p["children"]
    need(len(children) == 180, "actual_180_fresh_child_process_receipts")
    seen = set()
    for child, arm in zip(children, arms):
        key = (child["scenario"], child["block"], child["arm"])
        process_path = run_dir / f"{arm['Scenario']}-{arm['Block']}" / arm["Arm"] / f"child-process-{arm['Arm']}.json"
        process = read_json(process_path)
        expected_argv = ["unshare", "-Urn", "sh", "-eu", "-c", 'ip link set lo up\nip addr add 198.51.100.20/32 dev lo\nexec "$@"',
                         "netpilot-current-fair20", str(binary_path), "-test.run=^TestScopedAuthorityFair20IndependentNativeArms$", "-test.v"]
        need(key == (arm["Scenario"], arm["Block"], arm["Arm"]) and key not in seen and child["namespace"] == arm["ActualNamespace"] and
             child["argv_isolated"] == ["unshare", "-Urn", "sh", "-eu", "-c"] and
             child["argv"] == process["argv"] == expected_argv and
             child["interfaces"] == arm["ActualInterfaces"] == ["lo"] and
             child["owned_ipv4"] == sorted(arm["ActualIPv4"]) == ["127.0.0.1/8", "198.51.100.20/32"] and
             type(child["pid"]) is int and child["pid"] == process["pid"] == arm["ActualPID"] > 0 and
             type(child["exit"]) is int and type(process["exit"]) is int and child["exit"] == process["exit"] == 0 and
             arm["FinishedUnixNS"] <= process["observed_finished_unix_ns"] <= p["run_finished_unix_ns"],
             "actual_child_process_namespace_owned_address_join")
        seen.add(key)


def verify(run_dir, repo=REPO, audit_smoke=False):
    """Return safe labels/counts.  Incomplete data always accepted_full=False."""
    run_dir, repo = Path(run_dir), Path(repo)
    result = {"accepted_full_batch": False, "evidence_level": EVIDENCE,
              "physical_nonlocal": False, "whole_goal": False, "audit_only": audit_smoke,
              "errors": [], "children": 0, "scheduled_rows_retained": 0,
              "complete_rows": 0, "failed_rows_retained": 0, "fully_validated_children": 0}

    def check(label, function):
        try:
            return function()
        except (Rejected, KeyError, TypeError, IndexError, OSError, ValueError) as exc:
            reason = str(exc) if isinstance(exc, Rejected) else "required_raw_field_or_file_invalid"
            result["errors"].append(label + ":" + reason)
            return None

    def contracts():
        need(sha((run_dir / "contract-v1.json").read_bytes()) == V1_SHA and
             sha((run_dir / "contract-v2.json").read_bytes()) == V2_SHA, "both_exact_frozen_contracts")

    check("contracts", contracts)
    summary = check("summary", lambda: read_json(run_dir / "summary.json"))
    if summary is None:
        return result
    entries = summary.get("results", [])
    need(isinstance(entries, list) and len(entries) <= 180, "summary_children_bound")
    result["children"] = len(entries)
    check("full_denominator", lambda: need(len(entries) == summary.get("completed_children") == 180 and
                                           summary.get("scheduled_requests") == 480 and summary.get("smoke") is False, "full_180_not_smoke_required"))
    protocol = check("descriptor", lambda: Protocol((repo / "contracts/netpilot/v1/schema.pb").read_bytes()))
    if protocol is None:
        return result
    arms, all_rows, pair_map = [], [], {}
    for index, entry in enumerate(entries, 1):
        key = (entry.get("scenario"), entry.get("block"), entry.get("arm"))
        label = f"child{index}"

        def load_arm():
            scenario, block, arm_name = key
            need(scenario in SCENARIOS and type(block) is int and 1 <= block <= 20 and arm_name in ARMS, "scheduled_child_identity")
            need(entry.get("exit") == 0 and not entry.get("invalid_result") and not entry.get("missing_result"), "all_failed_invalid_children_retained_reject")
            pair_dir = run_dir / f"{scenario}-{block}"
            pair = read_json(pair_dir / "pair-manifest.json")
            pair_map[scenario, block] = pair
            arm_dir = pair_dir / arm_name
            arm = read_json(arm_dir / "result.json")
            need(entry.get("result") == arm and entry["pair_manifest_sha256"] == pair["actual_manifest_sha256"], "raw_child_result_summary_join")
            arms.append(arm)
            all_rows.extend(arm["Rows"])
            validate_arm(arm, pair, arm_dir, protocol)
            return True

        if check(label, load_arm):
            result["fully_validated_children"] += 1
    result["scheduled_rows_retained"] = len(all_rows)
    result["complete_rows"] = sum(r.get("complete") is True for r in all_rows)
    result["failed_rows_retained"] = sum(r.get("complete") is False for r in all_rows)
    check("full_grid", lambda: grid(all_rows))

    def exact_schedules():
        need(len(pair_map) == 60, "full_60_paired_fixtures_required")
        global_runs = {p["global_run_id"] for p in pair_map.values()}
        need(len(global_runs) == 1, "one_fresh_global_run")
        emitted = []
        for scenario, block, order, cells in schedule(next(iter(global_runs))):
            pair = pair_map[scenario, block]
            validate_pair(pair, order, cells)
            pair_dir = run_dir / f"{scenario}-{block}"
            need(read_json(pair_dir / "schedule.json") == cells, "raw_frozen_schedule_join")
            need(sha((pair_dir / "actual-manifest.json").read_bytes()) == pair["actual_manifest_sha256"] and
                 read_json(pair_dir / "actual-manifest.json") == pair["expected_manifest"], "actual_prepared_pair_manifest")
            keyfile = Path(pair["private_key_path"])
            need(keyfile.resolve().parent == pair_dir.resolve() and keyfile.name == "owned-leaf-key.pem" and
                 keyfile.is_file() and not keyfile.is_symlink() and keyfile.stat().st_mode & 0o777 == 0o600 and
                 pair_dir.stat().st_mode & 0o777 == 0o700, "owned_pair_key_path_permissions_no_key_read")
            emitted.extend((scenario, block, name) for name in order)
        need(emitted == [(e.get("scenario"), e.get("block"), e.get("arm")) for e in entries], "exact_180_seeded_arm_order")
        need(len({p["stable_fixture_plan"]["CASHA256"] for p in pair_map.values()}) == 60, "fresh_new_CA_per_pair")
        previous = 0
        for arm in arms:
            need(previous <= arm["StartedUnixNS"] <= arm["FinishedUnixNS"], "serial_actual_arms_no_parallel_traffic")
            previous = arm["FinishedUnixNS"]

    check("schedule_pairs", exact_schedules)
    check("preflight", lambda: validate_preflight(run_dir, repo, arms))
    result["accepted_full_batch"] = not audit_smoke and not result["errors"] and result["fully_validated_children"] == 180
    result["schema_sha256"] = SCHEMA_SHA
    return result


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("run_dir", type=Path)
    parser.add_argument("--repo", type=Path, default=REPO)
    parser.add_argument("--audit-smoke", action="store_true", help="diagnostics only; never full acceptance")
    args = parser.parse_args()
    try:
        result = verify(args.run_dir, args.repo, args.audit_smoke)
    except (Rejected, OSError, ValueError, TypeError, KeyError) as exc:
        result = {"accepted_full_batch": False, "errors": [str(exc) if isinstance(exc, Rejected) else "report_unreadable"],
                  "physical_nonlocal": False, "whole_goal": False}
    print(json.dumps(result, sort_keys=True))
    return 0 if result["accepted_full_batch"] else 1


if __name__ == "__main__":
    raise SystemExit(main())
