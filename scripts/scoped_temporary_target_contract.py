"""Pure JSON projection checks for current-scoped temporary target routes.

Successful validation proves only schema/correlation consistency. It never
attests a native match, grants permission, installs a route, validates a
private handle, or promotes a returned connection to application success.
The production bridge checker owns envelope/fingerprint/journal validation.
"""

from __future__ import annotations

import ipaddress
import re
import unicodedata
from typing import Any


class ScopedTemporaryTargetContractError(ValueError):
    pass


_SHA = re.compile(r"sha256:[0-9a-f]{64}\Z")
_LINEAGE = re.compile(r"s1:[0-9a-f]{32}\Z")
_RUNTIME = re.compile(r"rn1:[0-9a-f]{32}\Z")
_DECIMAL = re.compile(r"(?:0|[1-9][0-9]*)\Z")
_U64, _I64, _U32 = (1 << 64)-1, (1 << 63)-1, (1 << 32)-1
_DIAL = {"failed", "cancelled", "deadline", "returned_connection", "returned_packet_connection"}
_STATE = {"active", "revoked", "expired", "invalidated"}
_EXEC = {"unavailable", "pending_install", "confirmed_active", "confirmed_inactive"}
_LEGACY_PREVIEW = {"authority", "matchScope", "candidates", "selectedPath"}
_LEGACY_RECORD = {"authority", "matchScope", "selectedPath", "sourceObservation", "recentUses"}
_NONPUBLIC = tuple(ipaddress.ip_network(x) for x in (
    "0.0.0.0/8", "10.0.0.0/8", "100.64.0.0/10", "127.0.0.0/8", "169.254.0.0/16",
    "172.16.0.0/12", "192.0.0.0/24", "192.0.2.0/24", "192.168.0.0/16", "198.18.0.0/15",
    "198.51.100.0/24", "203.0.113.0/24", "224.0.0.0/4", "240.0.0.0/4",
    "::/128", "::1/128", "fc00::/7", "fe80::/10", "ff00::/8", "2001:db8::/32"))


def _check(condition: Any, field: str) -> None:
    if not condition:
        raise ScopedTemporaryTargetContractError(field)


def _object(value: Any, allowed: set[str], required: set[str], field: str) -> dict[str, Any]:
    _check(isinstance(value, dict) and required <= set(value) <= allowed, f"{field}: missing/unknown/executable fields")
    return value


def _text(value: Any, field: str, limit: int = 256) -> str:
    _check(isinstance(value, str) and value and value == value.strip(), f"{field}: bounded nonempty text required")
    try:
        encoded = value.encode("utf-8")
    except UnicodeError as error:
        raise ScopedTemporaryTargetContractError(f"{field}: invalid UTF-8") from error
    _check(len(encoded) <= limit and not any(unicodedata.category(c) == "Cc" for c in value), f"{field}: bounded nonempty text required")
    return value


def _sha(value: Any, field: str) -> str:
    _check(isinstance(value, str) and _SHA.fullmatch(value), f"{field}: exact SHA-256 required")
    return value


def _number(value: Any, field: str, maximum: int = _U64, minimum: int = 0) -> int:
    _check(type(value) is int or isinstance(value, str) and len(value) <= 20 and _DECIMAL.fullmatch(value), f"{field}: canonical integer required")
    parsed = int(value)
    _check(minimum <= parsed <= maximum, f"{field}: integer out of range")
    return parsed


def _time(value: Any, field: str, minimum: int = 1) -> int:
    return _number(value, field, _I64, minimum)


def _boolean(value: Any, field: str) -> bool:
    _check(type(value) is bool, f"{field}: boolean required")
    return value


def _id(value: Any, prefix: str, field: str) -> str:
    _check(isinstance(value, str) and re.fullmatch(re.escape(prefix)+r"[0-9a-f]{32}", value), f"{field}: exact record/review ID required")
    return value


def _state_version(value: Any, field: str) -> tuple[str, int]:
    v = _object(value, {"lineage", "generation"}, {"lineage", "generation"}, field)
    _check(isinstance(v["lineage"], str) and _LINEAGE.fullmatch(v["lineage"]), f"{field}.lineage")
    return v["lineage"], _number(v["generation"], field+".generation", minimum=1)


def _ip(value: Any, field: str, public: bool = False) -> Any:
    text = _text(value, field, 64)
    _check("%" not in text, f"{field}: scoped address forbidden")
    try:
        address = ipaddress.ip_address(text)
    except ValueError as error:
        raise ScopedTemporaryTargetContractError(f"{field}: IP address required") from error
    if public:
        _check(str(address) == text and not getattr(address, "ipv4_mapped", None)
               and not any(address.version == prefix.version and address in prefix for prefix in _NONPUBLIC), f"{field}: canonical public address required")
    return getattr(address, "ipv4_mapped", None) or address


def _target(value: Any, field: str) -> tuple[Any, ...]:
    v = _object(value, {"kind", "value", "port", "protocol", "family"}, {"kind", "value", "port", "protocol", "family"}, field)
    _check(v["protocol"] in {"tcp", "udp"} and v["family"] in {"any", "ipv4", "ipv6"}, field+": protocol/family")
    text = _text(v["value"], field+".value", 253)
    if v["kind"] == "domain":
        _check(text == text.lower() and all(re.fullmatch(r"[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?", x) for x in text.split("."))
               and text not in {"localhost", "local"} and not text.endswith((".localhost", ".local")), field+": canonical nonlocal domain")
        try:
            ipaddress.ip_address(text)
        except ValueError:
            pass
        else:
            raise ScopedTemporaryTargetContractError(field+": literal cannot be domain")
    else:
        address = _ip(text, field+".value", True)
        _check(v["kind"] == ("ipv4" if address.version == 4 else "ipv6") and v["family"] == v["kind"], field+": address kind/family mismatch")
    return v["kind"], text, _number(v["port"], field+".port", 65535, 1), v["protocol"], v["family"]


def _publication(value: Any, field: str) -> tuple[Any, ...]:
    keys = {"ownerEpoch", "artifactSha256", "nativeEpoch", "ruleRevision", "proxyRevision"}
    v = _object(value, keys, keys, field)
    return (_text(v["ownerEpoch"], field+".ownerEpoch"), _sha(v["artifactSha256"], field+".artifactSha256"),
            _number(v["nativeEpoch"], field+".nativeEpoch", minimum=1), _text(v["ruleRevision"], field+".ruleRevision"), _text(v["proxyRevision"], field+".proxyRevision"))


def _chain(value: Any, field: str) -> tuple[str, ...]:
    _check(isinstance(value, list) and 1 <= len(value) <= 8, field+": actual chain bound 1..8")
    return tuple(_text(name, field+"[]") for name in value)


def _candidate(value: Any, field: str) -> tuple[Any, ...]:
    required = {"candidateReference", "direction", "rootName", "rootRuntimeIdentity", "leafName", "adapterChain"}
    v = _object(value, required | {"generations"}, required, field)
    _check(v["direction"] in {"direct", "proxy"}, field+".direction")
    _check(isinstance(v["rootRuntimeIdentity"], str) and _RUNTIME.fullmatch(v["rootRuntimeIdentity"]), field+".rootRuntimeIdentity")
    generations = v.get("generations", [])
    _check(isinstance(generations, list) and len(generations) <= 8, field+".generations: bound 0..8")
    parsed, seen = [], set()
    for generation in generations:
        g = _object(generation, {"objectIdentity", "childIdentity", "generation"}, {"objectIdentity", "childIdentity", "generation"}, field+".generation")
        obj, child = _text(g["objectIdentity"], field+".objectIdentity"), _text(g["childIdentity"], field+".childIdentity")
        _check(obj not in seen, field+": duplicate selection edge")
        seen.add(obj)
        parsed.append((obj, child, _number(g["generation"], field+".generation", minimum=1)))
    return (_text(v["candidateReference"], field+".candidateReference"), v["direction"], _text(v["rootName"], field+".rootName"),
            v["rootRuntimeIdentity"], _text(v["leafName"], field+".leafName"), _chain(v["adapterChain"], field+".adapterChain"), tuple(parsed))


def _observation(value: Any, target: tuple[Any, ...], field: str) -> tuple[int, int]:
    keys = {"attemptReference", "startedAtUnixMs", "settledAtUnixMs", "dialOutcome", "originalDestinationIp", "destinationIp", "destinationIsFakeIp"}
    v = _object(value, keys, keys-{"destinationIsFakeIp"}, field)
    _text(v["attemptReference"], field+".attemptReference")
    started, settled = _time(v["startedAtUnixMs"], field+".started"), _time(v["settledAtUnixMs"], field+".settled")
    _check(settled >= started and v["dialOutcome"] in _DIAL, field+": original time/outcome")
    _check(not (target[3] == "tcp" and v["dialOutcome"] == "returned_packet_connection" or target[3] == "udp" and v["dialOutcome"] == "returned_connection"), field+": wrong transport outcome")
    original, actual = _ip(v["originalDestinationIp"], field+".originalDestinationIp"), _ip(v["destinationIp"], field+".destinationIp", True)
    fake = _boolean(v.get("destinationIsFakeIp", False), field+".destinationIsFakeIp")
    _check((original != actual) if fake else (original == actual), field+": inconsistent original mapping flag")
    _check(target[0] == "domain" or target[1] == v["destinationIp"], field+": actual address does not match literal target")
    return started, settled


def validate_scoped_temporary_context(value: Any, *, at_unix_ms: Any = None, narrowed: bool = False) -> dict[str, Any]:
    """Validate detached facts, optionally current at a supplied trusted time."""
    keys = {"grant", "captureReference", "observationReference", "target", "ruleSpace", "bindingOrdinal", "actualRuleIndex", "ruleFingerprint", "originalAdapter", "networkContextId", "dnsContextId", "publication", "issuedAtUnixMs", "validUntilUnixMs", "candidates", "selectedCandidate", "observation", "verifiedAddresses", "hostSource", "hostConfidence", "dnsValidUntilUnixMs", "schemaVersion", "originalCandidateReference", "originalDirection", "catalogCaptureId", "enhancementCaptureId", "originalObservedAtUnixMs", "observationValidUntilUnixMs"}
    required = keys-{"bindingOrdinal", "selectedCandidate", "verifiedAddresses", "dnsValidUntilUnixMs"}
    v = _object(value, keys, required, "scoped.context")
    _check(_number(v["schemaVersion"], "context.schema", _U32) == 1, "context.schema")
    gkeys = {"profileId", "profileContentSha256", "configurationRevision", "recordId", "recordRevision", "recordSha256", "collectionRevision", "slotRevision", "scopeSha256", "catalogIdentitySha256", "publication", "issuedAtUnixMs", "validUntilUnixMs"}
    g = _object(v["grant"], gkeys, gkeys, "context.grant")
    _text(g["profileId"], "grant.profileId", 128); _id(g["recordId"], "egr1:", "grant.recordId")
    _number(g["recordRevision"], "grant.recordRevision", minimum=1)
    for key in gkeys & {"profileContentSha256", "configurationRevision", "recordSha256", "collectionRevision", "slotRevision", "scopeSha256", "catalogIdentitySha256"}: _sha(g[key], "grant."+key)
    _check(_publication(g["publication"], "grant.publication") == _publication(v["publication"], "context.publication"), "context: foreign publication")
    target = _target(v["target"], "context.target")
    for key in ("captureReference", "observationReference", "ruleSpace", "originalAdapter", "networkContextId", "dnsContextId", "originalCandidateReference", "catalogCaptureId", "enhancementCaptureId"): _text(v[key], "context."+key)
    _sha(v["ruleFingerprint"], "context.ruleFingerprint")
    _number(v.get("bindingOrdinal", 0), "context.bindingOrdinal", _U32)
    _number(v["actualRuleIndex"], "context.actualRuleIndex", _U32)  # Presence incl. real index zero; never guess from ordinal.
    issued, until = _time(v["issuedAtUnixMs"], "context.issued"), _time(v["validUntilUnixMs"], "context.until")
    seen, original_until = _time(v["originalObservedAtUnixMs"], "context.originalSeen"), _time(v["observationValidUntilUnixMs"], "context.originalUntil")
    gi, gu = _time(g["issuedAtUnixMs"], "grant.issued"), _time(g["validUntilUnixMs"], "grant.until")
    _check(gi <= issued < until <= gu and until-issued <= 30000 and seen <= issued and seen < original_until <= seen+30000 and until <= original_until, "context: metadata renewed original source deadline")
    _, settled = _observation(v["observation"], target, "context.observation")
    _check(seen <= settled < original_until, "context: original settled fact outside its actual source window")
    candidates = v["candidates"]
    _check(isinstance(candidates, list) and 1 <= len(candidates) <= 8, "context.candidates: bound 1..8")
    parsed = [_candidate(c, "context.candidates[]") for c in candidates]
    _check(len({c[0] for c in parsed}) == len(parsed), "context: duplicate candidate reference")
    _check(v["originalDirection"] in {"direct", "proxy"}, "context.originalDirection")
    if not narrowed:
        _check(any(c[0] == v["originalCandidateReference"] and c[1] == v["originalDirection"] and c[2] == v["originalAdapter"] for c in parsed), "context: original branch missing")
    if "selectedCandidate" in v:
        _check(_candidate(v["selectedCandidate"], "context.selectedCandidate") in parsed, "context: selected branch does not match retained choice")
    if narrowed:
        _check(len(parsed) == 1 and "selectedCandidate" in v, "record: frozen source must retain exactly its selected branch")
    source, confidence = v["hostSource"], v["hostConfidence"]
    _check(source in {"explicit", "dns", "fake_ip", "sniffed", "destination_ip", "hosts"} and confidence in {"observed", "corroborated", "current_mapping"}, "context: missing actual target provenance")
    dns_until = _time(v.get("dnsValidUntilUnixMs", 0), "context.dnsUntil", 0)
    if target[0] == "domain":
        _check(source != "destination_ip", "context: literal source cannot assert domain")
        if source == "fake_ip": _check(confidence == "current_mapping" and dns_until == 0, "context: fake-IP has no renewable DNS TTL")
        if source == "dns" or source == "hosts" and dns_until: _check(dns_until >= until and confidence != "current_mapping", "context: finite DNS deadline renewed")
    else:
        _check(source == "destination_ip" and confidence == "observed" and dns_until == 0, "context: literal provenance")
    addresses = v.get("verifiedAddresses", [])
    _check(isinstance(addresses, list) and len(addresses) <= (1 if narrowed else 8), "context: verified addresses bound")
    seen_addresses = set()
    for address in addresses:
        akeys = {"address", "verificationIdentitySha256", "verifiedAtUnixMs", "validUntilUnixMs"}
        a = _object(address, akeys, akeys, "context.verifiedAddress")
        _ip(a["address"], "verified.address", True); _sha(a["verificationIdentitySha256"], "verified.identity")
        verified, valid = _time(a["verifiedAtUnixMs"], "verified.at"), _time(a["validUntilUnixMs"], "verified.until")
        _check(target[0] == "domain" and target[3] == "tcp" and a["address"] == v["observation"]["destinationIp"] and settled <= verified < valid <= verified+120000 and a["address"] not in seen_addresses, "context: unrelated/missing completed exact-address comparison")
        seen_addresses.add(a["address"])
    if at_unix_ms is not None:
        at = _time(at_unix_ms, "context.readTime")
        _check(issued <= at < until and settled <= at < original_until and at-settled < 30000, "context: original source expired")
        for a in addresses: _check(_time(a["verifiedAtUnixMs"], "verified.at") <= at < _time(a["validUntilUnixMs"], "verified.until"), "context: verification expired at preview")
    return v


def validate_scoped_temporary_target_request(operation: str, value: Any) -> None:
    if operation == "previewRuntimeTemporaryTargetRoute":
        keys = {"profileId", "expectedConfigurationRevision", "expectedSlotRevision", "durationSeconds", "scoped", "selectedCandidateReference", "comparisonReference"}
        q = _object(value, keys, {"profileId", "expectedConfigurationRevision", "expectedSlotRevision", "scoped"}, "preview.request")
        _text(q["profileId"], "preview.profileId", 128); _sha(q["expectedConfigurationRevision"], "preview.configuration"); _sha(q["expectedSlotRevision"], "preview.slot")
        _check(_number(q.get("durationSeconds", 0), "preview.duration", _U32) in {0, 300, 900, 1800}, "preview.duration")
        skeys = {"expectedStateVersion", "catalogIdentitySha256", "observationReference", "target", "grantRecordId", "grantRecordRevision", "grantRecordSha256", "grantSlotRevision"}
        s = _object(q["scoped"], skeys, skeys, "preview.scoped")
        _state_version(s["expectedStateVersion"], "request.stateVersion"); _target(s["target"], "request.target")
        _text(s["observationReference"], "request.observation"); _id(s["grantRecordId"], "egr1:", "request.grantId"); _number(s["grantRecordRevision"], "request.grantRevision", minimum=1)
        for key in ("catalogIdentitySha256", "grantRecordSha256", "grantSlotRevision"): _sha(s[key], "request."+key)
        if "selectedCandidateReference" in q: _text(q["selectedCandidateReference"], "request.candidate")
        if "comparisonReference" in q:
            _text(q["comparisonReference"], "request.comparison"); _check("selectedCandidateReference" in q, "comparison requires explicit candidate")
    elif operation == "readRuntimeTemporaryTargetRoute":
        q = _object(value, {"targetSlot", "record", "profileId"}, set(), "read.request")
        _check(len(q) == 1, "read: exactly one selector")
        if "profileId" in q: _text(q["profileId"], "read.profileId", 128)
        else:
            key = next(iter(q)); fields = {"profileId", "target" if key == "targetSlot" else "recordId"}
            selector = _object(q[key], fields, fields, "read.selector"); _text(selector["profileId"], "read.profileId", 128)
            if key == "targetSlot": _target(selector["target"], "read.target")
            else: _id(selector["recordId"], "ttr1:", "read.recordId")
    elif operation == "queryMutation":
        q = _object(value, {"ref"}, {"ref"}, "query.request")
        ref = _object(q["ref"], {"logicalId", "operation", "payloadFingerprint", "createdUnixMs", "expiresUnixMs"}, {"logicalId", "operation", "payloadFingerprint", "createdUnixMs", "expiresUnixMs"}, "query.ref")
        _text(ref["logicalId"], "query.logicalId"); _sha(ref["payloadFingerprint"], "query.fingerprint")
        _check(ref["operation"] in {"OPERATION_APPLY_RUNTIME_TEMPORARY_TARGET_ROUTE", "OPERATION_REVOKE_RUNTIME_TEMPORARY_TARGET_ROUTE"} and _time(ref["createdUnixMs"], "query.created") < _time(ref["expiresUnixMs"], "query.expires"), "query: original temporary mutation reference required")
    elif operation in {"applyRuntimeTemporaryTargetRoute", "revokeRuntimeTemporaryTargetRoute"}:
        apply = operation.startswith("apply")
        keys = {"profileId", "expectedSlotRevision", "previewId", "previewSha256"} if apply else {"profileId", "recordId", "expectedRecordRevision", "expectedRecordSha256", "expectedSlotRevision"}
        q = _object(value, keys, keys, "mutation.request"); _text(q["profileId"], "mutation.profileId", 128); _sha(q["expectedSlotRevision"], "mutation.slot")
        if apply: _id(q["previewId"], "ttrp1:", "mutation.preview"); _sha(q["previewSha256"], "mutation.previewHash")
        else: _id(q["recordId"], "ttr1:", "mutation.record"); _sha(q["expectedRecordSha256"], "mutation.recordHash"); _number(q["expectedRecordRevision"], "mutation.recordRevision", minimum=1)
    else:
        raise ScopedTemporaryTargetContractError("unsupported scoped temporary operation")


def _desired_state(value: Any) -> str:
    _check(isinstance(value, str) and value.startswith("RUNTIME_TEMPORARY_TARGET_ROUTE_STATE_"), "record.state")
    state = value.removeprefix("RUNTIME_TEMPORARY_TARGET_ROUTE_STATE_").lower()
    _check(state in _STATE, "record.state")
    return state


def _execution_status(value: Any, *, record: dict[str, Any] | None, observed: int, epoch: int) -> None:
    keys = {"state", "reasonCode", "observedAtUnixMs", "temporaryRoutesEpoch", "recordId", "recordRevision", "recordIdentitySha256", "ownerEpoch", "installationReference"}
    s = _object(value, keys, {"state", "reasonCode", "observedAtUnixMs"}, "installation.status")
    _text(s["reasonCode"], "installation.reason"); at = _time(s["observedAtUnixMs"], "installation.time")
    _check(isinstance(s["state"], str) and s["state"].startswith("RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_"), "installation.state")
    state = s["state"].removeprefix("RUNTIME_TEMPORARY_TARGET_EXECUTION_STATE_").lower(); _check(state in _EXEC and observed <= at <= observed+5000, "installation.state/time")
    if state == "unavailable":
        _check(set(s) <= {"state", "reasonCode", "observedAtUnixMs"}, "unavailable is not an installation receipt")
        return
    collection = _number(s.get("temporaryRoutesEpoch", 0), "installation.epoch", minimum=1)
    _check(collection <= epoch, "installation: future collection")
    _text(s.get("ownerEpoch"), "installation.owner"); _text(s.get("installationReference"), "installation.reference")
    if record:
        _check(s.get("recordId") == record["recordId"] and _number(s.get("recordRevision", 0), "installation.recordRevision", minimum=1) == _number(record["scoped"]["revision"], "record.originalRevision", minimum=1)
               and s.get("recordIdentitySha256") == record["recordSha256"] and s["ownerEpoch"] == record["scoped"]["source"]["publication"]["ownerEpoch"], "installation: wrong original record/source")
        desired = _desired_state(record["state"])
        if state == "confirmed_active": _check(desired == "active" and collection >= _number(record["scoped"]["revision"], "record.originalRevision", minimum=1) and at < _time(record["expiresAtUnixMs"], "record.expires"), "desired/expired/old instruction is not current installation")
        if state == "confirmed_inactive": _check(desired != "active" and collection >= _number(record["recordRevision"], "record.transitionRevision", minimum=1), "active/pending desired record cannot masquerade inactive")
    else:
        _check(state != "confirmed_active" and not ({"recordId", "recordRevision", "recordIdentitySha256"} & set(s)), "empty slot contains active/record receipt")
        if state == "confirmed_inactive": _check(collection == epoch, "empty slot confirmation needs current whole-collection floor")


def validate_scoped_temporary_record(value: Any, *, observed_at_unix_ms: Any, temporary_routes_epoch: Any) -> None:
    keys = {"recordId", "recordRevision", "recordSha256", "slotRevision", "state", "reasonCode", "mode", "createdAtUnixMs", "expiresAtUnixMs", "executionStatus", "scoped", "scopedRecentUses"}
    r = _object(value, keys, keys-{"scopedRecentUses"}, "record")
    state = _desired_state(r["state"]); _check(r["mode"] == "exclusive_path", "record.mode")
    for key in ("recordSha256", "slotRevision"): _sha(r[key], "record."+key)
    _id(r["recordId"], "ttr1:", "record.id"); revision = _number(r["recordRevision"], "record.revision", minimum=1); _text(r["reasonCode"], "record.reason")
    observed, epoch = _time(observed_at_unix_ms, "read.observed"), _number(temporary_routes_epoch, "read.epoch", minimum=1)
    _check(revision <= epoch, "record: future revision")
    skeys = {"schemaVersion", "recordId", "revision", "identitySha256", "profileId", "createdAtUnixMs", "expiresAtUnixMs", "source"}
    s = _object(r["scoped"], skeys, skeys, "record.scoped")
    _check(_number(s["schemaVersion"], "record.schema", _U32) == 1 and s["recordId"] == r["recordId"] and s["identitySha256"] == r["recordSha256"], "record: inconsistent original identity")
    original_revision = _number(s["revision"], "record.originalRevision", minimum=1)
    _check((original_revision == revision) if state == "active" else (original_revision < revision), "record: terminal/new wrapper revision confused with original execution")
    source = validate_scoped_temporary_context(s["source"], narrowed=True)
    _check(s["profileId"] == source["grant"]["profileId"], "record: foreign profile")
    created, expires = _time(r["createdAtUnixMs"], "record.created"), _time(r["expiresAtUnixMs"], "record.expires")
    _check(created == _time(s["createdAtUnixMs"], "scoped.created") and expires == _time(s["expiresAtUnixMs"], "scoped.expires")
           and expires-created in {300000, 900000, 1800000} and created <= observed, "record: renewed/invalid directive time")
    if state == "active": _check(observed < expires, "read: expired desired active record")
    selected, target = _candidate(source["selectedCandidate"], "record.selected"), _target(source["target"], "record.target")
    uses = r.get("scopedRecentUses", []); _check(isinstance(uses, list) and len(uses) <= 8, "record.uses: bound <=8")
    attempts = set()
    for use in uses:
        ukeys = {"schemaVersion", "attemptReference", "recordId", "recordRevision", "recordSha256", "startedAtUnixMs", "settledAtUnixMs", "dialOutcome", "candidateReference", "adapterChain", "originalDestinationIp", "destinationIp", "destinationIsFakeIp", "uploadBytes", "downloadBytes"}
        u = _object(use, ukeys, ukeys-{"destinationIsFakeIp", "uploadBytes", "downloadBytes"}, "record.use")
        _check(_number(u["schemaVersion"], "use.schema", _U32) == 1 and u["recordId"] == s["recordId"] and u["recordSha256"] == s["identitySha256"] and
               _number(u["recordRevision"], "use.revision", minimum=1) == original_revision and u["candidateReference"] == selected[0] and _chain(u["adapterChain"], "use.chain") == selected[5], "use: wrong original record/candidate/chain")
        started, settled = _observation({k: u[k] for k in ukeys & {"attemptReference", "startedAtUnixMs", "settledAtUnixMs", "dialOutcome", "originalDestinationIp", "destinationIp", "destinationIsFakeIp"} if k in u}, target, "use")
        _check(created <= started < expires and settled <= observed and u["attemptReference"] not in attempts, "use: stale allocation/duplicate/future fact")
        attempts.add(u["attemptReference"])
        for key in ("uploadBytes", "downloadBytes"): _number(u.get(key, 0), "use."+key)
    _execution_status(r["executionStatus"], record=r, observed=observed, epoch=epoch)


def validate_scoped_temporary_target_pair(operation: str, request: Any, response: Any, *, completed_unix_ms: Any = None) -> None:
    """Accept operation bodies or actual decoded execute envelopes; no I/O."""
    envelope = isinstance(request, dict) and "execute" in request
    q = _object(request["execute"], {operation}, {operation}, "request.execute")[operation] if envelope else request
    r = _object(response["execute"], {operation}, {operation}, "response.execute")[operation] if isinstance(response, dict) and "execute" in response else response
    if completed_unix_ms is None and isinstance(response, dict) and "completedUnixMs" in response: completed_unix_ms = response["completedUnixMs"]
    validate_scoped_temporary_target_request(operation, q)
    if operation == "previewRuntimeTemporaryTargetRoute":
        keys = {"profileId", "sourceStateVersion", "slotRevision", "durationSeconds", "previewId", "previewSha256", "previewValidUntilUnixMs", "replacesRecordId", "replacesRecordRevision", "appliesToNewConnections", "scoped"}
        v = _object(r, keys, {"profileId", "sourceStateVersion", "slotRevision", "durationSeconds", "appliesToNewConnections", "scoped"}, "preview.response")
        _check(v["profileId"] == q["profileId"] and v["slotRevision"] == q["expectedSlotRevision"] and _state_version(v["sourceStateVersion"], "response.stateVersion") == _state_version(q["scoped"]["expectedStateVersion"], "request.stateVersion"), "preview: scope/CAS/state mismatch")
        _check(_number(v["durationSeconds"], "preview.duration", _U32) == (_number(q.get("durationSeconds", 0), "request.duration", _U32) or 900) and _boolean(v["appliesToNewConnections"], "preview.newConnections"), "preview: scope widened to established bodies")
        context = validate_scoped_temporary_context(v["scoped"], at_unix_ms=completed_unix_ms)
        grant, ref = context["grant"], q["scoped"]
        _check(grant["profileId"] == q["profileId"] and grant["configurationRevision"] == q["expectedConfigurationRevision"] and context["observationReference"] == ref["observationReference"] and _target(context["target"], "response.target") == _target(ref["target"], "request.target"), "preview: actual target/reference/source changed")
        for response_key, request_key in (("catalogIdentitySha256", "catalogIdentitySha256"), ("recordId", "grantRecordId"), ("recordSha256", "grantRecordSha256"), ("slotRevision", "grantSlotRevision")):
            _check(grant[response_key] == ref[request_key], "preview: original confirmed grant relabeled")
        _check(_number(grant["recordRevision"], "grant.revision", minimum=1) == _number(ref["grantRecordRevision"], "request.grantRevision", minimum=1), "preview: grant revision changed")
        selected = q.get("selectedCandidateReference")
        if selected:
            _check(context.get("selectedCandidate", {}).get("candidateReference") == selected, "preview: selected actor changed")
            _id(v.get("previewId"), "ttrp1:", "preview.id"); _sha(v.get("previewSha256"), "preview.hash")
            valid = _time(v.get("previewValidUntilUnixMs"), "preview.until")
            _check(valid <= _time(context["validUntilUnixMs"], "context.until"), "preview: lease renewed original deadline")
            if completed_unix_ms is not None: _check(_time(completed_unix_ms, "response.completed") < valid <= _time(completed_unix_ms, "response.completed")+30000, "preview: expired/oversized review")
        else:
            _check(not ({"selectedCandidate"} & set(context)) and not ({"previewId", "previewSha256", "previewValidUntilUnixMs"} & set(v)), "read-only candidates minted an applyable review")
        _check(bool(context.get("verifiedAddresses", [])) == bool(q.get("comparisonReference")), "preview: requested exact comparison dropped or unrequested verification claimed")
        if "replacesRecordId" in v:
            _id(v["replacesRecordId"], "ttr1:", "preview.replaces"); _number(v.get("replacesRecordRevision", 0), "preview.replacesRevision", minimum=1)
        else: _check("replacesRecordRevision" not in v, "preview: replacement revision without identity")
    elif operation == "readRuntimeTemporaryTargetRoute":
        keys = {"profileId", "sourceStateVersion", "configurationRevision", "slotRevision", "records", "temporaryRoutesEpoch", "observedAtUnixMs", "complete", "emptySlotExecutionStatus"}
        v = _object(r, keys, keys-{"slotRevision", "records", "emptySlotExecutionStatus"}, "read.response")
        profile = q.get("profileId") or q.get("targetSlot", q.get("record", {}))["profileId"]
        _check(v["profileId"] == profile and _boolean(v["complete"], "read.complete"), "read: incomplete/foreign profile")
        _state_version(v["sourceStateVersion"], "read.state"); _sha(v["configurationRevision"], "read.configuration")
        observed, epoch = _time(v["observedAtUnixMs"], "read.observed"), _number(v["temporaryRoutesEpoch"], "read.epoch", minimum=1)
        records = v.get("records", []); _check(isinstance(records, list) and len(records) <= 80, "read.records: bound 16active+64terminal")
        seen, active, terminal, total_uses = set(), 0, 0, 0
        for record in records:
            validate_scoped_temporary_record(record, observed_at_unix_ms=observed, temporary_routes_epoch=epoch)
            _check(record["recordId"] not in seen and record["scoped"]["profileId"] == profile, "read: duplicate/foreign record"); seen.add(record["recordId"])
            if "record" in q: _check(record["recordId"] == q["record"]["recordId"], "read: wrong record filter")
            if "targetSlot" in q: _check(_target(record["scoped"]["source"]["target"], "record.target") == _target(q["targetSlot"]["target"], "request.target"), "read: wrong exact target filter")
            if _desired_state(record["state"]) == "active": active += 1
            else: terminal += 1
            total_uses += len(record.get("scopedRecentUses", []))
        _check(active <= 16 and terminal <= 64 and total_uses <= 64, "read: independent record/use history bounds")
        if "targetSlot" in q:
            _sha(v.get("slotRevision"), "read.emptyOrOccupiedSlot")
            if not records: _check("emptySlotExecutionStatus" in v, "read: no explicit empty-slot installation state")
        else: _check("slotRevision" not in v and "emptySlotExecutionStatus" not in v, "read: target slot fabricated for other selector")
        if "emptySlotExecutionStatus" in v:
            _check(not records and "targetSlot" in q, "read: empty status alongside record")
            _execution_status(v["emptySlotExecutionStatus"], record=None, observed=observed, epoch=epoch)
    elif operation == "queryMutation":
        v = _object(r, {"receipt", "committedProfileId", "temporaryTargetRoute"}, {"receipt"}, "query.response")
        receipt = _object(v["receipt"], {"ref", "state", "stateVersion", "terminalUnixMs"}, {"ref", "state"}, "query.receipt")
        _check(receipt["ref"] == q["ref"], "query: original mutation reference changed")
        if receipt["state"] != "MUTATION_STATE_COMMITTED":
            _check(not ({"temporaryTargetRoute", "committedProfileId"} & set(v)), "query: noncommitted reference carries desired record")
            return
        _state_version(receipt.get("stateVersion"), "query.stateVersion"); _time(receipt.get("terminalUnixMs"), "query.terminal")
        _text(v.get("committedProfileId"), "query.profileId", 128)
        result = _object(v.get("temporaryTargetRoute"), {"profileId", "recordId", "recordRevision", "recordSha256", "slotRevision", "expiresAtUnixMs", "temporaryRoutesEpoch", "state", "appliesToNewConnections"}, {"profileId", "recordId", "recordRevision", "recordSha256", "slotRevision", "expiresAtUnixMs", "temporaryRoutesEpoch", "state", "appliesToNewConnections"}, "query.result")
        _check(result["profileId"] == v["committedProfileId"] and _boolean(result["appliesToNewConnections"], "query.newConnections"), "query: wrong profile/new-connection scope")
        _id(result["recordId"], "ttr1:", "query.recordId"); _sha(result["recordSha256"], "query.recordHash"); _sha(result["slotRevision"], "query.slot"); _time(result["expiresAtUnixMs"], "query.expires")
        _check(_number(result["recordRevision"], "query.revision", minimum=1) <= _number(result["temporaryRoutesEpoch"], "query.epoch", minimum=1), "query: future record revision")
        _check(_desired_state(result["state"]) == ("active" if q["ref"]["operation"].startswith("OPERATION_APPLY_") else "revoked"), "query: wrong original mutation result")
    else:
        v = _object(r, {"profileId", "mutation", "result"}, {"profileId", "mutation"}, "mutation.response")
        _check(v["profileId"] == q["profileId"], "mutation: foreign profile")
        receipt = _object(v["mutation"], {"ref", "state", "stateVersion", "terminalUnixMs"}, {"ref", "state"}, "mutation.receipt")
        if envelope: _check(receipt["ref"] == request.get("mutationRef"), "mutation: changed original journal reference")
        if receipt["state"] != "MUTATION_STATE_COMMITTED":
            _check("result" not in v or not v["result"], "noncommitted mutation carries desired record")
            return
        _state_version(receipt.get("stateVersion"), "mutation.stateVersion"); _time(receipt.get("terminalUnixMs"), "mutation.terminal")
        keys = {"profileId", "recordId", "recordRevision", "recordSha256", "slotRevision", "expiresAtUnixMs", "temporaryRoutesEpoch", "state", "appliesToNewConnections"}
        result = _object(v.get("result"), keys, keys, "mutation.result")
        _check(result["profileId"] == q["profileId"] and _boolean(result["appliesToNewConnections"], "mutation.newConnections"), "mutation: foreign/widened scope")
        _id(result["recordId"], "ttr1:", "mutation.recordId"); _sha(result["recordSha256"], "mutation.recordSha"); _sha(result["slotRevision"], "mutation.slot")
        revision = _number(result["recordRevision"], "mutation.revision", minimum=1); epoch = _number(result["temporaryRoutesEpoch"], "mutation.epoch", minimum=1)
        _check(revision <= epoch and result["slotRevision"] != q["expectedSlotRevision"], "mutation: unchanged/future slot receipt")
        _time(result["expiresAtUnixMs"], "mutation.expires")
        if operation.startswith("apply"): _check(_desired_state(result["state"]) == "active", "apply: desired result is not active instruction")
        else: _check(_desired_state(result["state"]) == "revoked" and result["recordId"] == q["recordId"] and result["recordSha256"] == q["expectedRecordSha256"] and revision > _number(q["expectedRecordRevision"], "request.revision", minimum=1), "revoke: wrong exact original record/transition")
