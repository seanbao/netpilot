#!/usr/bin/env python3
"""Protect the one adaptive-routing planner and make legacy cutover debt explicit."""

from __future__ import annotations

import re
import sys
from dataclasses import dataclass
from pathlib import Path


REPOSITORY = Path(__file__).resolve().parents[1]


@dataclass(frozen=True)
class Violation:
    path: Path
    detail: str

    def render(self, repository: Path) -> str:
        try:
            display = self.path.relative_to(repository)
        except ValueError:
            display = self.path
        return f"{display}: {self.detail}"


@dataclass(frozen=True)
class LegacyDebt:
    name: str
    path: str
    needle: str
    expected_count: int = 1


BUILT_IN_POLICY_IDS = (
    "smart-balanced-v1",
    "low-latency-v1",
    "stable-v1",
    "large-transfer-v1",
    "direct-first-v1",
    "proxy-first-v1",
)

DATA_PLANE_ROOTS = (
    "mobile/mihomo",
    "third_party/mihomo",
    "ui/flutter/android/app/src/main/kotlin/app/netpilot/android",
)

# AR5 retired every registered alternate execution/reload debt. The empty tuple is deliberate: a
# new strategy switch, cache compiler, or unconditional reload consequence is a regression.
LEGACY_DEBTS = ()

def _production_files(root: Path) -> list[Path]:
    if not root.exists():
        return []
    result: list[Path] = []
    for suffix in ("*.go", "*.kt", "*.java"):
        result.extend(
            path
            for path in root.rglob(suffix)
            if not path.name.endswith("_test.go")
            and "/test/" not in path.as_posix()
            and "/androidTest/" not in path.as_posix()
        )
    return result


def _go_code(source: str) -> str:
    """Mask comments/literal contents, preserving offsets and empty string guards."""
    def mask(match: re.Match[str]) -> str:
        token = match.group()
        masked = "".join("\n" if char == "\n" else " " for char in token)
        if token[0] in ('"', "'", "`"):
            return token[0] + masked[1:-1] + token[-1]
        return masked

    return re.sub(r'//[^\n]*|/\*[\s\S]*?\*/|"(?:\\.|[^"\\])*"|\'(?:\\.|[^\'\\])*\'|`[^`]*`', mask, source)


def _go_block(code: str, opening: int) -> tuple[str, int] | None:
    """Return a balanced block in masked Go source, including its end offset."""
    if opening < 0 or code[opening:opening + 1] != "{":
        return None
    depth = 0
    for index in range(opening, len(code)):
        if code[index] == "{":
            depth += 1
        elif code[index] == "}":
            depth -= 1
            if depth == 0:
                return code[opening + 1:index], index + 1
    return None


def _go_function_body(code: str, name: str) -> str:
    definitions = list(re.finditer(rf"\bfunc\s+(?:\([^)]*\)\s*)?{re.escape(name)}\s*\(", code))
    if len(definitions) != 1:
        return ""
    block = _go_block(code, code.find("{", definitions[0].end()))
    return block[0] if block else ""


def _has_terminal_selection(body: str, *, special: bool, observed_capture: bool = False, contextual: bool = False) -> bool:
    adapter = r"metadata\.SpecialProxy" if special else r'""'
    selector = "applyRouteResolutionSelection" if special else "applyRouteResolutionSelectionWithNativeRules" + ("Context" if contextual else "")
    parent = r"ctx,\s*" if contextual and not special else ""
    helper = "" if special else r",\s*helper"
    observation = "" if special else ((r"observed\s*=\s*" if observed_capture else "") +
        r"observeActualTargetMatch\s*\(metadata,\s*proxy,\s*rule,\s*resolution\)\s*")
    return re.search(
        r"if\s+err\s*==\s*nil\s*&&\s*proxy\s*!=\s*nil\s*\{\s*"
        r"bindMatchedRuleAuthority\s*\(metadata,\s*matchAuthority\)\s*"
        r"resolution\s*:=\s*publishRouteResolution\s*\(metadata,\s*proxy\.Name\(\),\s*rule,\s*currentMode,\s*"
        + adapter + r"\)\s*" + observation + r"proxy\s*=\s*" + selector
        + r"\(" + parent + r"metadata,\s*proxy,\s*resolution" + helper + r"\)\s*\}\s*return\s*$",
        body,
    ) is not None


def _has_resolution_terminals(tunnel_code: str) -> bool:
    # The ordinary TCP lane retains the exact private match for settlement.
    # Its old signature is a delegation wrapper, not a second matcher. Both
    # forms retain the same two terminal publications and no outbound work.
    observed_capture = re.search(r"\bfunc\s+resolveMetadataWithObservedTarget\s*\(", tunnel_code) is not None
    contextual = re.search(r"\bfunc\s+resolveMetadataWithObservedTargetContext\s*\(", tunnel_code) is not None
    wrapper = _go_function_body(tunnel_code, "resolveMetadata")
    if observed_capture:
        if re.fullmatch(r"\s*proxy,\s*rule,\s*_,\s*err\s*=\s*resolveMetadataWithObservedTarget\(metadata\)\s*return\s*", wrapper) is None:
            return False
        body = _go_function_body(tunnel_code, "resolveMetadataWithObservedTarget")
    else:
        body = wrapper
    if contextual:
        # These are exact delegation wrappers. The context-aware function is
        # the same matcher/publication owner, not another resolution pipeline.
        if not observed_capture or re.fullmatch(
            r"\s*return\s+resolveMetadataWithObservedTargetContext\(context\.Background\(\),\s*metadata\)\s*", body,
        ) is None or re.fullmatch(
            r"\s*proxy,\s*rule,\s*_,\s*err\s*=\s*resolveMetadataWithObservedTargetContext\(ctx,\s*metadata\)\s*return\s*",
            _go_function_body(tunnel_code, "resolveMetadataContext"),
        ) is None:
            return False
        body = _go_function_body(tunnel_code, "resolveMetadataWithObservedTargetContext")
        if re.match(
            r"\s*if\s+ctx\s*==\s*nil\s*\{\s*err\s*=\s*fmt\.Errorf\(\"[^\"]*\"\)\s*return\s*\}\s*"
            r"if\s+err\s*=\s*ctx\.Err\(\);\s*err\s*!=\s*nil\s*\{\s*return\s*\}", body,
        ) is None:
            return False
    special = re.search(r'if\s+metadata\.SpecialProxy\s*!=\s*""\s*\{', body)
    special_block = _go_block(body, special.end() - 1) if special else None
    if not special_block or not _has_terminal_selection(special_block[0], special=True):
        return False
    normal_body = body[special_block[1]:]
    mode_switch = re.search(r"switch\s+currentMode\s*\{", normal_body)
    mode_block = _go_block(normal_body, mode_switch.end() - 1) if mode_switch else None
    if not mode_block or not re.search(
        r"default:\s*proxy,\s*rule,\s*err\s*=\s*match\(metadata,\s*helper\)\s*$",
        mode_block[0],
    ):
        return False
    return (
        tunnel_code.count("publishRouteResolution(") == body.count("publishRouteResolution(") == 2
        and tunnel_code.count("applyRouteResolutionSelection(") == body.count("applyRouteResolutionSelection(") == 1
        and tunnel_code.count("applyRouteResolutionSelectionWithNativeRules(") == body.count("applyRouteResolutionSelectionWithNativeRules(") == (0 if contextual else 1)
        and tunnel_code.count("applyRouteResolutionSelectionWithNativeRulesContext(") == body.count("applyRouteResolutionSelectionWithNativeRulesContext(") == (1 if contextual else 0)
        and tunnel_code.count("observeActualTargetMatch(") == body.count("observeActualTargetMatch(") == 1
        and re.search(r"helper\s*:=\s*C\.RuleMatchHelper\s*\{", normal_body[:mode_switch.start()]) is not None
        and _has_terminal_selection(normal_body[mode_block[1]:], special=False, observed_capture=observed_capture, contextual=contextual)
        and not re.search(r"\b(?:DialContext|ListenPacketContext|dialTCPRoutePlan)\s*\(", body)
    )


def _has_preallocation_native_rule_context(resolution_code: str) -> bool:
    body = _go_function_body(resolution_code, "applyRouteResolutionSelectionWithNativeRules")
    contextual = re.search(r"\bfunc\s+applyRouteResolutionSelectionWithNativeRulesContext\s*\(", resolution_code) is not None
    validation = ""
    if contextual:
        if re.fullmatch(
            r"\s*return\s+applyRouteResolutionSelectionWithNativeRulesContext\(context\.Background\(\),\s*metadata,\s*original,\s*resolution,\s*helper\)\s*", body,
        ) is None:
            return False
        body = _go_function_body(resolution_code, "applyRouteResolutionSelectionWithNativeRulesContext")
        if re.match(
            r"\s*if\s+resolution\.nativeRuleContext\s*!=\s*nil\s*\|\|\s*metadata\s*==\s*nil\s*\{\s*return\s+original\s*\}\s*"
            r"if\s+parent\s*==\s*nil\s*\|\|\s*parent\.Err\(\)\s*!=\s*nil\s*\{\s*return\s+original\s*\}\s*"
            r"validation,\s*cancelValidation\s*:=\s*context\.WithTimeout\(parent,\s*MaxRouteScopedValidationDuration\)\s*"
            r"defer\s+cancelValidation\(\)\s*", body,
        ) is None:
            return False
        validation = r"validation:\s*validation,\s*"
    matcher = _go_function_body(resolution_code, "MatchNativeRule")
    native_match = matcher.find("rule.Match(ctx.metadata, ctx.helper)")
    return (
        re.search(
            r"ctx\s*:=\s*&routeNativeRuleContext\s*\{\s*" + validation + r"resolution:\s*resolution,\s*"
            r"metadata:\s*metadata,\s*original:\s*original,\s*helper:\s*helper,",
            body,
        ) is not None
        and re.search(
            r"ctx\.active\.Store\(true\)\s*resolution\.nativeRuleContext\s*=\s*ctx\s*"
            r"defer\s+ctx\.active\.Store\(false\)\s*"
            r"return\s+applyRouteResolutionSelection\(metadata,\s*original,\s*resolution\)\s*$",
            body,
        ) is not None
        and resolution_code.count("rule.Match(ctx.metadata, ctx.helper)") == matcher.count("rule.Match(ctx.metadata, ctx.helper)") == 1
        and native_match >= 0
        and all(token in matcher[:native_match] for token in (
            "!ctx.active.Load()", "!ruleauthority.IsCurrent(r.AuthoritySource)",
            "!ctx.inMatch.CompareAndSwap(false, true)", "defer ctx.inMatch.Store(false)",
        ))
        and not re.search(r"\bgo\s+", body + matcher)
    )


def _tls_hello_race_violations(repository: Path) -> list[Violation]:
    tunnel = repository / "third_party/mihomo/tunnel"
    violations: list[Violation] = []

    def code(path: Path) -> str:
        return _go_code(path.read_text(encoding="utf-8")) if path.exists() else ""

    def compact(body: str) -> str:
        return re.sub(r"\s+", "", body)

    race_path = tunnel / "route_scoped_tls_race.go"
    race = code(race_path)
    writer = _go_function_body(race, "writeSealedClientHello")
    if not re.search(r"socket\s+C\.Conn,\s*hello\s+\*sealedClientHello\)\s+error", race) or not re.fullmatch(
        r"if!a\.authorized\(ctx\)\{returnC\.ErrScopedExecutionRevoked\}"
        r"n,err:=socket\.Write\(\[\]byte\(hello\.wire\)\)"
        r"a\.helloWritten=time\.Now\(\)ifa\.overlappedPeer&&n>0\{a\.overlapBytes=n"
        r"reviews\.tcpHelloOverlapWrites\.Add\(1\)reviews\.tcpHelloOverlapBytes\.Add\(int64\(n\)\)\}"
        r"iferr!=nil\{returnerr\}"
        r"ifn!=len\(hello\.wire\)\{returnio\.ErrShortWrite\}returnnil", compact(writer)
    ):
        violations.append(Violation(race_path, "pre-winner writer must accept and write only a sealed ClientHello"))

    # Active measurements have no inbound stream. This metered writer is
    # private to the one verified TLS client below. Never allow an equivalent
    # writer to appear in a business handoff or on a speculative race socket.
    background_path = tunnel / "route_scoped_background.go"
    background = code(background_path)
    bg_write = compact(_go_function_body(background, "Write"))
    bg_read = compact(_go_function_body(background, "Read"))
    bg_tls = compact(_go_function_body(background, "backgroundTLS"))
    bg_pair = compact(_go_function_body(background, "CompareBackgroundTLS"))
    if (bg_write != "ifint64(len(buf))>8<<10-c.upload{return0,io.ErrShortWrite}"
                    "n,err:=c.Conn.Write(buf)c.upload+=int64(n)returnn,err"
            or bg_read != "room:=int64(32<<10)-c.downloadifroom<=0{return0,io.ErrUnexpectedEOF}"
                          "ifroom<int64(len(buf)){buf=buf[:room]}n,err:=c.Conn.Read(buf)c.download+=int64(n)returnn,err"
            or "if!job.ClaimBackgroundPair(ctx,f,original,other){return}" not in bg_pair
            or "roots,err:=x509.SystemCertPool()iferr!=nil||roots==nil||ctx.Err()!=nil||!job.BackgroundCurrent(ctx){return}" not in bg_pair
            or "f.backgroundTLS(ctx,job,s.actor,ip,roots,&r)" not in bg_pair
            or len(re.findall(r"\broots\b", background)) != 5
            or "m:=f.metadata.WithFixedDialAddress(ip)" not in bg_tls
            or bg_tls.count("actor.allocationCurrent(ctx,m)") != 3
            or "if!actor.allocationCurrent(ctx,m){return}start:=time.Now()r.dialed=true"
               "conn,err:=actor.entry.DialContext(ctx,m)" not in bg_tls
            or "counted:=&backgroundTLSConn{Conn:conn}" not in bg_tls
            or "client:=tls.Client(counted,&tls.Config{ServerName:name,MinVersion:tls.VersionTLS12,RootCAs:roots})"
               "ifclient.HandshakeContext(ctx)!=nil{return}" not in bg_tls
            or "state.HandshakeComplete&&len(state.VerifiedChains)>0&&!state.DidResume" not in bg_tls
            or len(re.findall(r"\bbackgroundTLSConn\s*\{", background)) != 1
            or len(re.findall(r"\bcounted\b", background)) != 4
            or len(re.findall(r"\bclient\b", background)) != 3
            or re.search(r"\b(?:inbound|sealedClientHello|InsecureSkipVerify|ClientSessionCache)\b", background)):
        violations.append(Violation(background_path, "background TLS needs one bounded verified handshake without business data"))

    # Cover additional functions/files as well as the original two writers.
    # Hash inputs and the two post-handoff TCP wrapper methods are existing
    # non-speculative owners. A second call through any owner must still fail.
    writers = {
        "route_dial.go": [("completeTCPRouteHandshake", "remote.Write(peekBytes)")],
        "route_scoped_tls_race.go": [("writeSealedClientHello", "socket.Write([]byte(hello.wire))"),
                                     ("run", "inbound.Write(winner.response.wire)")],
        "route_scoped_tcp_outcome.go": [("Write", "c.Conn.Write(b)"), ("WriteBuffer", "c.Write(b.Bytes())")],
        "route_scoped_background.go": [("Write", "c.Conn.Write(buf)")],
    }
    write_ref = re.compile(r"\.\s*(?:Write|WriteString|WriteBuffer|WriteTo|ReadFrom|Copy|CopyN|CopyBuffer)\b")
    seal_constructors = 0
    for path in tunnel.glob("*.go"):
        if path.name.endswith("_test.go"):
            continue
        source = code(path)
        if path != background_path and re.search(r"\bbackgroundTLSConn\b|\.\s*backgroundTLS\s*\(", source):
            violations.append(Violation(path, "background TLS cannot be reused by general writers"))
        handshake_calls = len(re.findall(r"\bcompleteTCPRouteHandshake\s*\(", source))
        if handshake_calls != int(path.name in ("route_dial.go", "tunnel.go")):
            violations.append(Violation(path, "the sole general handshake writer requires one post-dial caller"))
        if path != race_path and re.search(r"\bwriteSealedClientHello\s*\(", source):
            violations.append(Violation(path, "each attempt can write its sealed ClientHello only once"))
        seal_constructors += len(re.findall(r"(?<!\*)\bsealedClientHello\s*\{", source))
        if re.search(r"\bnew\s*\(\s*sealedClientHello\b|\.wire\s*=(?!=)", source):
            violations.append(Violation(path, "only full wire inspection may seal a ClientHello"))
        for owner, call in writers.get(path.name, []):
            body = _go_function_body(source, owner)
            if compact(body).count(call) != 1:
                violations.append(Violation(path, f"TCP write escaped its sole reviewed owner {owner}"))
            source = source.replace(call, "", 1)
        if path.name in ("route_resolution.go", "rule_provider_semantic.go"):
            source = re.sub(r"\b(?:digest|h)\.Write\(", "(", source)
        if path.name in ("connection.go", "route_scoped_packet_fallback.go"):
            source = re.sub(r"\b(?:pc|a\.io)\.(?:WriteTo|ReadFrom)\(", "(", source)
        if write_ref.search(source):
            violations.append(Violation(path, "unreviewed general writer in the tunnel TCP path"))

    hello_path = tunnel / "route_scoped_tls_hello.go"
    inspect = compact(_go_function_body(code(hello_path), "inspectScopedClientHello"))
    # _go_code masks the diagnostic string in the second return position.
    sealed = 'return&sealedClientHello{wire:string(record),offer:offer},""'
    fragments = compact(_go_function_body(code(hello_path), "bufferedClientHelloMessage"))
    flight = (
        'record:=peekBytes(size)ifrecord==nil{reviews.tcpHelloIncomplete.Add(1)returnnil,""}'
        'message:=record[5:]ifc.Buffered()!=size{record=peekBytes(c.Buffered())'
        'message=bufferedClientHelloMessage(record,size,c.Reader().Size())'
        'ifmessage==nil{reviews.tcpHelloTrailing.Add(1)returnnil,""}}'
        'offer,ok:=parseScopedClientHello(message)if!ok{reviews.declinedClientHello(offer.rejection)returnnil,""}'
        'reviews.acceptedClientHello(&offer,len(record)!=size)' + sealed)
    if (not inspect.endswith(flight)
            or "first<6||len(wire)-first<6||len(wire)>maxClientHelloRecord||len(wire)>=capacity||wire[5]!=1" not in fragments
            or "n>=maxClientHelloRecords||len(tail)<6||!bytes.Equal(tail[:3],wire[:3]){returnnil}" not in fragments
            or "size==0||size>len(tail)-5{returnnil}msg=append(msg,tail[5:5+size]...)tail=tail[5+size:]" not in fragments
            or not fragments.endswith("iflen(msg)<4||clientHelloLength(msg)!=len(msg){returnnil}returnmsg")
            or seal_constructors != 1):
        violations.append(Violation(hello_path, "only full wire inspection may seal a ClientHello"))

    if ('c.SetReadDeadline(deadline)!=nil{reviews.tcpHelloIncomplete.Add(1)returnnil,""}' not in inspect
            or "buffered:=c.Buffered()>=nif!buffered&&!time.Now().Before(deadline){returnnil}b,err:=c.Peek(n)"
               "iferr!=nil||!buffered&&!time.Now().Before(deadline){returnnil}returnb" not in inspect):
        violations.append(Violation(hello_path, "ClientHello socket reads require the shared inspection deadline"))

    exchange = compact(_go_function_body(race, "exchange"))
    if (exchange.count("writeSealedClientHello(ctx,a,socket,hello)") != 1
            or compact(race).count("writeSealedClientHello(") != 2):
        violations.append(Violation(race_path, "each attempt can write its sealed ClientHello only once"))

    run = compact(_go_function_body(race, "run"))
    cleanup = ("for_,a:=rangeattempts{ifa!=winner&&a.stopAndJoin()!=nil{cancel()}}"
               "if!r.connectOnly&&len(attempts)==1{reviews.tcpHelloStandby.idle.Add(1)}"
               "ifwinner==nil||ctx.Err()!=nil{winner.stopAndJoin()"
               "ifctx.Err()==nil&&failed==len(r.actors)&&r.current(ctx){returnnil,failed}returnnil,0}")
    publish = "inbound.Write(winner.response.wire)"
    join = compact(_go_function_body(race, "stopAndJoin"))
    if (cleanup not in run or publish not in run or run.index(cleanup) >= run.index(publish)
            or "<-winner.done" not in run[run.index(cleanup):run.index(publish)]
            or "||!winner.authorized(ctx){winner.stopAndJoin()returnnil,0}" not in run[run.index(cleanup):run.index(publish)]
            or not re.search(r"a\.cancel\(\).*a\.stopped=truea\.closeLocked\(\).*<-a\.donereturna\.closeErr", join)):
        violations.append(Violation(race_path, "server prefix requires acknowledged loser close and join before publication"))

    plain_path = tunnel / "route_scoped_plain_race.go"
    plain = code(plain_path)
    gate = compact(_go_function_body(plain, "plainOpening"))
    setup = compact(_go_function_body(plain, "connect"))
    receipt = compact(_go_function_body(plain, "readyForRelay"))
    handoff = "ifr.connectOnly{returnr.promoteReady(winner,attempts),0}"
    if (cleanup not in run or run.count("promoteReady(") != 1 or handoff not in run
            or run.index(cleanup) >= run.index(handoff)
            or "<-winner.doneif!winner.authorized(ctx)||winner.conn.SetDeadline(time.Time{})!=nil"
               "{winner.stopAndJoin()returnnil,0}" not in run[run.index(cleanup):run.index(handoff)]
            or "ifr.connectOnly&&(len(r.actors)!=2||inbound!=nil||hello!=nil)" not in run
            or "caseC.Direct,C.Socks5,C.Http,C.Hysteria2:caseC.Vless:ifindex!=0||!p.execution.original{returnnil,nil}default:returnnil,nil" not in gate
            or "!isRouteScopedCoreTicket(first.selectionTicket)" not in gate
            or "t.ClaimPlainTCPRace(first.execution.candidateIdentity,next.execution.candidateIdentity)" not in gate
            or "ifrelease==nil{returnnil,nil}" not in gate
            or "actors:r.actors[:2:2]" not in gate or "N.NeedHandshake(socket)" not in receipt
            or "r.BoundTo(p,p.attemptID.Load())" not in receipt
            or "C.IsActualScopedProxySetupReceipt(r.receipt)&&r.receipt.BoundTo(p,p.attemptID.Load())" not in receipt
            or "a.ready=a.readyForRelay(socket)if!a.ready&&(a.peer!=nil||a.actor.branch[len(a.actor.branch)-1].Type()==C.Hysteria2){returnerrScopedPlainUnverified}" not in setup):
        violations.append(Violation(plain_path, "plain TCP requires an authorized pair, eager setup proof and joined handoff"))

    # Hysteria2 is lazy by default. Only a scoped, payload-free CONNECT
    # and a complete success frame on that exact stream allow adoption.
    hy_path = tunnel.parent / "adapter/outbound/hysteria2_response.go"
    hy = code(hy_path)
    hy_dial = compact(_go_function_body(code(hy_path.with_name("hysteria2.go")), "DialContext"))
    prepare = compact(_go_function_body(hy, "prepareConnect"))
    frame = compact(_go_function_body(hy, "completeHysteria2Response"))
    owner = compact(_go_function_body(plain, "PrepareScopedHysteria2"))
    if ("actualHysteria2Owner(metadata.RouteScopedExecution)&&C.ScopedProxySetupObservationEnabled(ctx,metadata)" not in hy_dial
            or "owner.PrepareScopedHysteria2(ctx,metadata,observed,observed.prepareConnect)" not in hy_dial
            or "a==nil||!a.connectOnly" not in owner or "a.actor!=p||a.metadata!=m" not in owner
            or "!a.hysteriaStarted.CompareAndSwap(false,true)" not in owner
            or "iferr:=prepare(ctx,current);err!=nil{returnerr}if!current(){returnC.ErrScopedExecutionRevoked}a.hysteriaReady=true" not in owner
            or "returna.hysteriaReady&&a.metadata.UnderlayGeneration==statistic.UnderlayGeneration()" not in receipt
            or "!c.started.CompareAndSwap(false,true)" not in prepare
            or "c.SetDeadline(deadline)" not in prepare or "context.AfterFunc(ctx," not in prepare
            or "n,err:=c.Write(nil)" not in prepare or len(write_ref.findall(hy)) != 1
            or "!completeHysteria2Response(c.hysteria2ResponseStream,0)" not in prepare
            or "maxMessage,maxPadding=2048,4096" not in frame or "s.Peek(frame[:end])" not in frame
            or "n==end&&frame[0]==status" not in frame or not frame.endswith("returnpeek(offset)")):
        violations.append(Violation(hy_path, "Hysteria2 setup requires scoped one-shot empty write and complete acknowledgment"))

    native = tunnel / "route_scoped_tcp_sequence.go"
    core = repository / "internal/appservice/enhancement_runtime_binding.go"
    selection = repository / "internal/appservice/enhancement_target_selection.go"
    claim = compact(_go_function_body(code(native), "claimScopedTLSHelloRace"))
    if ('case!primary.execution.facts.Hedge:returnnil,""' not in claim
            or "ifcurrent==nil||delay!=scopedTLSOpeningDelay&&delay<50*time.Millisecond||delay>2*time.Second{returnnil,why}" not in claim
            or compact(_go_function_body(code(core), "allowsTLSHelloRace")) !=
            "returnb.Permissions.Hedge!=nil&&*b.Permissions.Hedge&&policy.MaxParallelAttempts==2&&policy.FallbackPermissions.AllowHedge"
            or compact(_go_function_body(code(selection), "ClaimTLSHelloRace")) !=
            "delay,current,_:=t.ClaimTLSHelloRaceWithReason(ctx,candidates)returndelay,current"
            or "!p.lease.private.binding.allowsTLSHelloRace(p.learner.collection.private.planning.Behavior)||"
            not in compact(_go_function_body(code(selection), "ClaimTLSHelloRaceWithReason"))):
        violations.append(Violation(core, "TLS race requires the winning grant Hedge permission and canonical parallelism"))
    comparison = tunnel / "route_scoped_tls_comparison.go"
    timer = compact(_go_function_body(code(comparison), "openingTimer"))
    if (not timer.startswith("ifr.stagger!=scopedTLSOpeningDelay||len(r.actors)<2{returnr.stagger,nil}")
            or "if!ok||!isRouteScopedCoreTicket(t){returnr.stagger,nil}" not in timer
            or "if!suggested{iflink,ok:=t.(interface{TransportTLSOpening()(bool,bool)});ok{"
               "ifproposed,treatment:=link.TransportTLSOpening();proposed{if!treatment{returnr.stagger,&transportControl}"
               "if!transportPilotBudget.take(time.Since(siblingPilotStart)){transportDeferred.Add(1)returnr.stagger,nil}"
               "return2*scopedTLSOpeningDelay,&transportPilot}}returnr.stagger,nil}"
               "ifpilot{if!siblingPilotBudget.take(time.Since(siblingPilotStart))"
               "{reviews.siblingDeferred.Add(1)returnr.stagger,nil}returnsiblingOpeningDelay,&reviews.siblingPilot}"
               "returnr.stagger,&reviews.siblingControl" not in timer
            or "delay:=r.staggervarcomparison*siblingRaceTotalsif!r.connectOnly{delay,comparison=r.openingTimer()}" not in run
            or "timer:=time.NewTimer(delay)" not in run):
        violations.append(Violation(comparison, "sibling timing requires a scoped opening, Core proposal and pilot budget"))
    return violations


def check(repository: Path = REPOSITORY) -> list[Violation]:
    violations: list[Violation] = []

    appservice = repository / "internal/appservice"
    planner_definitions: list[Path] = []
    if appservice.exists():
        definition = re.compile(r"\bfunc\s+PlanRuntimePath\s*\(")
        for path in appservice.glob("*.go"):
            if path.name.endswith("_test.go"):
                continue
            if definition.search(path.read_text(encoding="utf-8")):
                planner_definitions.append(path)
    expected_planner = repository / "internal/appservice/runtime_plan.go"
    if planner_definitions != [expected_planner]:
        violations.append(
            Violation(
                expected_planner,
                "adaptive routing must retain exactly one production PlanRuntimePath owner; "
                f"found {[str(path.relative_to(repository)) for path in planner_definitions]}",
            )
        )
    elif expected_planner.read_text(encoding="utf-8").count("routing.Rank(") != 1:
        violations.append(
            Violation(
                expected_planner,
                "PlanRuntimePath must delegate exactly once to the one canonical routing.Rank",
            )
        )

    snapshot_planner_pattern = re.compile(r"\bfunc\s+BuildRuntimeRoutePlanSnapshot\s*\(")
    snapshot_planner_owners = [
        path
        for path in _production_files(appservice)
        if snapshot_planner_pattern.search(path.read_text(encoding="utf-8"))
    ]
    expected_snapshot_planner = repository / "internal/appservice/runtime_route_plan_snapshot.go"
    if snapshot_planner_owners != [expected_snapshot_planner]:
        violations.append(
            Violation(
                expected_snapshot_planner,
                "adaptive routing must retain exactly one Core RoutePlanSnapshot composition owner",
            )
        )
    else:
        snapshot_planner_source = _go_code(expected_snapshot_planner.read_text(encoding="utf-8"))
        for token, expected_count in (
            ("routing.RouteEnforcementEnforce", 1),
            ("routing.ResolveRuleConstraint(", 1),
            ("routing.Rank(", 1),
            ("routing.BuildRoutePlanSnapshot(", 1),
        ):
            if snapshot_planner_source.count(token) != expected_count:
                violations.append(
                    Violation(
                        expected_snapshot_planner,
                        f"Core snapshot composition stage count differs for {token}: want {expected_count}",
                    )
                )
        stages = tuple(snapshot_planner_source.find(token) for token in (
            "routing.RouteEnforcementEnforce", "routing.ResolveRuleConstraint(",
            "routing.Rank(", "routing.BuildRoutePlanSnapshot(",
        ))
        if min(stages) < 0 or list(stages) != sorted(stages):
            violations.append(Violation(
                expected_snapshot_planner,
                "Core snapshot composition must enforce and resolve its original constraint before the one Rank and snapshot build",
            ))

    control_owner = repository / "internal/controlv1/runtime_host_operations.go"
    if not control_owner.exists() or control_owner.read_text(encoding="utf-8").count(
        "appservice.PlanRuntimePath("
    ) != 1:
        violations.append(
            Violation(
                control_owner,
                "control.v1 OP123 must delegate exactly once to the single Core planner",
            )
        )
    control_source = control_owner.read_text(encoding="utf-8") if control_owner.exists() else ""
    for token in ("e.Service.RuntimeConfig(", "request.GetSnapshot() != nil"):
        if token not in control_source:
            violations.append(
                Violation(
                    control_owner,
                    f"OP123 must read authoritative Core state and reject the retired Host snapshot: {token}",
                )
            )

    control_schema = repository / "contracts/netpilot/v1/common.proto"
    if not control_schema.exists() or control_schema.read_text(encoding="utf-8").count(
        "OPERATION_PLAN_RUNTIME_PATHS = 123;"
    ) != 1:
        violations.append(
            Violation(
                control_schema,
                "the unified planner must keep the versioned OP123 operation identity",
            )
        )
    if not control_schema.exists() or control_schema.read_text(encoding="utf-8").count(
        "OPERATION_BUILD_ROUTE_PLAN_SNAPSHOT = 133;"
    ) != 1:
        violations.append(
            Violation(
                control_schema,
                "the lightweight snapshot read must keep the versioned OP133 operation identity",
            )
        )

    monitor = repository / (
        "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
        "RuntimeConnectionMonitor.kt"
    )
    monitor_source = monitor.read_text(encoding="utf-8") if monitor.exists() else ""
    for token in (
        "runtimePathPlanner: AndroidRuntimePathPlanningPort",
        "runtimePathPlanner.plan(",
    ):
        if token not in monitor_source:
            violations.append(
                Violation(
                    monitor,
                    f"Android runtime monitor must consume the single typed planner seam: {token}",
                )
            )
    if "PlanRuntimePathsRequest" in monitor_source:
        violations.append(
            Violation(
                monitor,
                "runtime monitor must not construct a second OP123 client or reinterpret policy",
            )
        )

    host_internal = repository / (
        "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
        "AndroidHostInternalRuntimeCore.kt"
    )
    host_internal_source = host_internal.read_text(encoding="utf-8") if host_internal.exists() else ""
    for token in (
        "setContext(it.toPlanningContext(",
        "private fun AndroidRuntimeSnapshot.toPlanningContext(",
        "Operation.OPERATION_BUILD_ROUTE_PLAN_SNAPSHOT",
        "setBuildRoutePlanSnapshot(request)",
        "validateRoutePlanSnapshotResponse(",
        "AndroidRoutePlanSnapshotExpectation(",
    ):
        if token not in host_internal_source:
            violations.append(
                Violation(
                    host_internal,
                    f"Android OP123 must send only a Core identity fence and consume typed RoutePlan: {token}",
                )
            )
    selector = repository / (
        "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/RuntimePathSelector.kt"
    )
    selector_source = selector.read_text(encoding="utf-8") if selector.exists() else ""
    if "val routePlan: RuntimeRoutePlanEvidence?" not in selector_source:
        violations.append(
            Violation(
                selector,
                "Android OP123 decision must retain typed RoutePlan evidence",
            )
        )
    for token in ("setSnapshot(it.toPlanningSnapshot())", "toPlanningSnapshot(): RuntimePathPlanningSnapshot"):
        if token in host_internal_source:
            violations.append(
                Violation(
                    host_internal,
                    f"Android must not reintroduce Host-projected policy into OP123: {token}",
                )
            )

    routing_root = repository / "internal/routing"
    routing_files = _production_files(routing_root)
    routing_symbols = (
        ("CanonicalPolicySpec", re.compile(r"\btype\s+CanonicalPolicySpec\s+struct\s*\{"), "internal/routing/types.go"),
        ("PathGraph", re.compile(r"\btype\s+PathGraph\s+struct\s*\{"), "internal/routing/types.go"),
        ("BuildPathGraph", re.compile(r"\bfunc\s+BuildPathGraph\s*\("), "internal/routing/path_graph.go"),
        ("CompileCanonicalPolicy", re.compile(r"\bfunc\s+CompileCanonicalPolicy\s*\("), "internal/routing/policy_compile.go"),
        ("ValidateCanonicalPolicySpec", re.compile(r"\bfunc\s+ValidateCanonicalPolicySpec\s*\("), "internal/routing/canonical.go"),
        ("RoutePlan", re.compile(r"\btype\s+RoutePlan\s+struct\s*\{"), "internal/routing/rank_types.go"),
        ("PrepareRankContext", re.compile(r"\bfunc\s+PrepareRankContext\s*\("), "internal/routing/rank_prepare.go"),
        ("Rank", re.compile(r"\bfunc\s+Rank\s*\("), "internal/routing/rank.go"),
        ("RuleConstraint", re.compile(r"\btype\s+RuleConstraint\s+struct\s*\{"), "internal/routing/rule_constraint.go"),
        ("ResolveRuleConstraint", re.compile(r"\bfunc\s+ResolveRuleConstraint\s*\("), "internal/routing/rule_constraint.go"),
        ("BuildCandidateScope", re.compile(r"\bfunc\s+BuildCandidateScope\s*\("), "internal/routing/rule_constraint.go"),
        ("RoutePlanSnapshot", re.compile(r"\btype\s+RoutePlanSnapshot\s+struct\s*\{"), "internal/routing/route_plan_snapshot.go"),
        ("BuildRoutePlanSnapshot", re.compile(r"\bfunc\s+BuildRoutePlanSnapshot\s*\("), "internal/routing/route_plan_snapshot.go"),
        ("ValidateRoutePlanSnapshot", re.compile(r"\bfunc\s+ValidateRoutePlanSnapshot\s*\("), "internal/routing/route_plan_snapshot.go"),
        ("CanonicalRoutePlanSnapshotBytes", re.compile(r"\bfunc\s+CanonicalRoutePlanSnapshotBytes\s*\("), "internal/routing/route_plan_snapshot.go"),
        ("ParseCanonicalRoutePlanSnapshot", re.compile(r"\bfunc\s+ParseCanonicalRoutePlanSnapshot\s*\("), "internal/routing/route_plan_snapshot.go"),
    )
    for symbol, pattern, expected_relative in routing_symbols:
        owners = [path for path in routing_files if pattern.search(path.read_text(encoding="utf-8"))]
        expected = repository / expected_relative
        if owners != [expected]:
            violations.append(
                Violation(
                    expected,
                    f"adaptive routing must retain exactly one production {symbol} owner; "
                    f"found {[str(path.relative_to(repository)) for path in owners]}",
                )
            )
    routing_source = "\n".join(path.read_text(encoding="utf-8") for path in routing_files)
    spec_match = re.search(
        r"\btype\s+CanonicalPolicySpec\s+struct\s*\{(?P<body>.*?)\}",
        routing_source,
        re.DOTALL,
    )
    if spec_match is not None and re.search(r"\b(?:BuiltIn|Strategy|Mode)\b", spec_match.group("body")):
        violations.append(
            Violation(
                repository / "internal/routing/types.go",
                "CanonicalPolicySpec must contain behavior parameters, never built-in identity, mode, or strategy",
            )
        )
    if spec_match is not None:
        for token in ("AdaptiveScope", "EnforcementMode"):
            if token not in spec_match.group("body"):
                violations.append(
                    Violation(
                        repository / "internal/routing/types.go",
                        f"CanonicalPolicySpec must retain boundary-aware field {token}",
                    )
                )
    for policy_id in BUILT_IN_POLICY_IDS:
        if policy_id in routing_source:
            violations.append(
                Violation(
                    routing_root,
                    f"canonical routing model/compiler must not consume built-in policy ID {policy_id}",
                )
            )
    if routing_source.count("func normalizeLegacyStrategy(") != 1:
        violations.append(
            Violation(
                repository / "internal/routing/policy_compile.go",
                "legacy strategy may be translated only once at the CanonicalPolicySpec compile boundary",
            )
        )
    rank_owner = repository / "internal/routing/rank.go"
    rank_source = rank_owner.read_text(encoding="utf-8") if rank_owner.exists() else ""
    if re.search(r"\.(?:Strategy|BuiltIn)|switch\s+.*(?:Strategy|BuiltIn)", rank_source):
        violations.append(
            Violation(
                rank_owner,
                "Rank must consume canonical parameters and never branch on strategy or built-in identity",
            )
        )
    if '"ignore_all_rules"' in routing_source:
        violations.append(
            Violation(
                routing_root,
                "canonical routing must not expose a scope that ignores rule constraints",
            )
        )
    evidence_match = re.search(
        r"\btype\s+RuleResolutionEvidence\s+struct\s*\{(?P<body>.*?)\}",
        routing_source,
        re.DOTALL,
    )
    evidence_body = evidence_match.group("body") if evidence_match is not None else ""
    if evidence_match is None or "Kind" not in evidence_body or re.search(
        r"\b(?:Source|CandidatePaths|ForbiddenPaths)\b",
        evidence_body,
    ):
        violations.append(
            Violation(
                repository / "internal/routing/rule_constraint.go",
                "data-plane RuleResolutionEvidence must carry kind/fingerprint/original path only; "
                "constraint source and candidate metadata remain Core-owned",
            )
        )

    snapshot_owner = repository / "internal/routing/route_plan_snapshot.go"
    snapshot_source = snapshot_owner.read_text(encoding="utf-8") if snapshot_owner.exists() else ""
    for token in (
        "MaxRoutePlanSnapshotPlans             = 4_096",
        "MaxRoutePlanSnapshotBytes             = 1024 * 1024",
        "PlanIdentitySHA256",
        "DroppedPlanCount",
        "routePlanSnapshotContentSHA256(",
        "BuildCandidateScope(",
    ):
        if token not in snapshot_source:
            violations.append(
                Violation(
                    snapshot_owner,
                    f"RoutePlanSnapshot omitted bounded canonical invariant: {token}",
                )
            )

    mihomo_tunnel_root = repository / "third_party/mihomo/tunnel"
    mihomo_tunnel_files = _production_files(mihomo_tunnel_root)
    resolution_symbols = (
        ("RouteResolution", re.compile(r"\btype\s+RouteResolution\s+struct\s*\{")),
        ("SetRouteResolutionObserver", re.compile(r"\bfunc\s+SetRouteResolutionObserver\s*\(")),
        ("publishRouteResolution", re.compile(r"\bfunc\s+publishRouteResolution\s*\(")),
        ("SetRouteResolutionSelector", re.compile(r"\bfunc\s+SetRouteResolutionSelector\s*\(")),
        ("applyRouteResolutionSelection", re.compile(r"\bfunc\s+applyRouteResolutionSelection\s*\(")),
        ("applyRouteResolutionSelectionWithNativeRules", re.compile(r"\bfunc\s+applyRouteResolutionSelectionWithNativeRules\s*\(")),
        ("applyRouteResolutionSelectionWithNativeRulesContext", re.compile(r"\bfunc\s+applyRouteResolutionSelectionWithNativeRulesContext\s*\(")),
        ("MatchNativeRule", re.compile(r"\bfunc\s+\([^)]*\)\s*MatchNativeRule\s*\(")),
    )
    resolution_owner = repository / "third_party/mihomo/tunnel/route_resolution.go"
    for symbol, pattern in resolution_symbols:
        owners = [
            path
            for path in mihomo_tunnel_files
            for _ in pattern.finditer(_go_code(path.read_text(encoding="utf-8")))
        ]
        if owners != [resolution_owner] and not (symbol.endswith("Context") and not owners):
            violations.append(
                Violation(
                    resolution_owner,
                    f"Mihomo must retain exactly one typed {symbol} owner; "
                    f"found {[str(path.relative_to(repository)) for path in owners]}",
                )
            )
    resolution_source = (
        resolution_owner.read_text(encoding="utf-8") if resolution_owner.exists() else ""
    )
    if not _has_preallocation_native_rule_context(_go_code(resolution_source)):
        violations.append(Violation(
            resolution_owner,
            "native rule matching must use the same original metadata/helper in the synchronous preallocation selector, fenced by its active lifetime and current authority",
        ))
    for forbidden in ("DialContext(", "ListenPacketContext(", "routing.Rank("):
        if forbidden in resolution_source:
            violations.append(
                Violation(
                    resolution_owner,
                    f"rule-resolution observation seam must not execute or rank routes: {forbidden}",
                )
            )
    tunnel_owner = repository / "third_party/mihomo/tunnel/tunnel.go"
    tunnel_source = tunnel_owner.read_text(encoding="utf-8") if tunnel_owner.exists() else ""
    metadata_owner_pattern = re.compile(r"\bfunc\s+resolveMetadata\s*\(")
    metadata_owners = [
        path
        for path in mihomo_tunnel_files
        for _ in metadata_owner_pattern.finditer(_go_code(path.read_text(encoding="utf-8")))
    ]
    observed_metadata_pattern = re.compile(r"\bfunc\s+resolveMetadataWithObservedTarget\s*\(")
    observed_metadata_owners = [
        path for path in mihomo_tunnel_files
        for _ in observed_metadata_pattern.finditer(_go_code(path.read_text(encoding="utf-8")))
    ]
    context_metadata_owners = [
        [path for path in mihomo_tunnel_files for _ in re.finditer(
            rf"\bfunc\s+{symbol}\s*\(", _go_code(path.read_text(encoding="utf-8")),
        )]
        for symbol in ("resolveMetadataContext", "resolveMetadataWithObservedTargetContext")
    ]
    extra_publication_callers = [
        path
        for path in mihomo_tunnel_files
        if path != tunnel_owner and re.search(
            r"\bpublishRouteResolution\s*\(",
            re.sub(
                r"\bfunc\s+publishRouteResolution\s*\(", "func observationDefinition(",
                _go_code(path.read_text(encoding="utf-8")),
            ),
        )
    ]
    if metadata_owners != [tunnel_owner] or observed_metadata_owners not in ([], [tunnel_owner]) or any(owners not in ([], [tunnel_owner]) for owners in context_metadata_owners) or extra_publication_callers or not _has_resolution_terminals(_go_code(tunnel_source)):
        violations.append(
            Violation(
                tunnel_owner,
                "typed resolution must be published only at the two terminal paths of the one "
                "resolveMetadata owner, after real rule match and before outbound dial",
            )
        )

    connect_probe_owner = repository / "mobile/mihomo/connect_probe.go"
    mobile_mihomo_files = _production_files(repository / "mobile/mihomo")
    connect_probe_owners = [
        path
        for path in mobile_mihomo_files
        if re.search(
            r"\bfunc\s+ConnectProbePathsJSON\s*\(",
            path.read_text(encoding="utf-8"),
        )
    ]
    if connect_probe_owners != [connect_probe_owner]:
        violations.append(
            Violation(
                connect_probe_owner,
                "automatic probing must retain exactly one bounded native connect-only owner",
            )
        )
    connect_probe_source = (
        connect_probe_owner.read_text(encoding="utf-8") if connect_probe_owner.exists() else ""
    )
    for token in (
        "maxConnectProbeCandidates = 2",
        "context.WithTimeout(",
        "connectProbeDialSlots",
    ):
        if token not in connect_probe_source:
            violations.append(
                Violation(
                    connect_probe_owner,
                    f"native connect-only probe omitted bounded invariant: {token}",
                )
            )
    if "connection.Write(" in connect_probe_source:
        violations.append(
            Violation(
                connect_probe_owner,
                "automatic connect-only probe must never write business bytes",
            )
        )

    mobile_snapshot_owner = repository / "mobile/mihomo/route_plan_snapshot.go"
    mobile_snapshot_files = _production_files(repository / "mobile/mihomo")
    mobile_snapshot_owners = [
        path
        for path in mobile_snapshot_files
        if re.search(
            r"\bfunc\s+InstallRoutePlanSnapshotJSON\s*\(",
            path.read_text(encoding="utf-8"),
        )
    ]
    if mobile_snapshot_owners != [mobile_snapshot_owner]:
        violations.append(
            Violation(
                mobile_snapshot_owner,
                "Mihomo must retain exactly one atomic RoutePlanSnapshot install owner",
            )
        )
    mobile_snapshot_source = (
        mobile_snapshot_owner.read_text(encoding="utf-8")
        if mobile_snapshot_owner.exists()
        else ""
    )
    for token in (
        "atomic.Pointer[installedRoutePlanSnapshotState]",
        "routing.ParseCanonicalRoutePlanSnapshot(",
        "ErrRoutePlanSnapshotStale",
        "ErrRoutePlanSnapshotConflict",
        "ErrRoutePlanSnapshotOwner",
        "func selectInstalledRoutePlan(",
        "entriesByFingerprint",
        "entry.Plan.ValidUntilUnixMS <= time.Now().UnixMilli()",
        "entry.Constraint.EnforcementMode == routing.RouteEnforcementEnforce",
    ):
        if token not in mobile_snapshot_source:
            violations.append(
                Violation(
                    mobile_snapshot_owner,
                    f"atomic snapshot install omitted fail-closed invariant: {token}",
                )
            )
    for forbidden in ("ReloadConfig(", "applyConfig(", "routing.Rank("):
        if forbidden in mobile_snapshot_source:
            violations.append(
                Violation(
                    mobile_snapshot_owner,
                    f"lightweight snapshot install must not execute a second route pipeline: {forbidden}",
                )
            )
    mihomo_mobile_owner = repository / "mobile/mihomo/mihomo.go"
    mihomo_mobile_source = (
        mihomo_mobile_owner.read_text(encoding="utf-8") if mihomo_mobile_owner.exists() else ""
    )
    if mihomo_mobile_source.count("clearInstalledRoutePlanSnapshot()") < 4:
        violations.append(
            Violation(
                mihomo_mobile_owner,
                "Init/config apply/TUN stop/network change must invalidate stale RoutePlanSnapshot",
            )
        )
    for token in (
        "tunnel.SetRouteResolutionSelector(selectInstalledRoutePlan)",
        "tunnel.ClearRouteResolutionSelector()",
    ):
        if token not in mihomo_mobile_source:
            violations.append(
                Violation(
                    mihomo_mobile_owner,
                    f"Mihomo lifecycle omitted process-stable snapshot selector fence: {token}",
                )
            )

    for token in (
        "MihomoConnectProbeClient()::probe",
        "routePlan.primary",
        "routePlan.secondary",
        "probeEnvironment(",
        "probeGate.tryStartProbe(",
    ):
        if token not in monitor_source:
            violations.append(
                Violation(
                    monitor,
                    f"runtime monitor omitted the one bounded adaptive probe path: {token}",
                )
            )
    for token in (
        "refreshRoutePlanSnapshotAfterMetricReport(receipt, claim)",
        "!refreshed.stateVersion.covers(receipt.commitEvidence.stateVersion)",
        "scheduleRoutePlanSnapshotInstall(refreshed, claim, fromObservation = true)",
    ):
        if token not in monitor_source:
            violations.append(
                Violation(
                    monitor,
                    f"accepted learning evidence omitted no-Reload snapshot refresh: {token}",
                )
            )
    for forbidden in (
        "MihomoDelayProbeRequest",
        "automaticProbeBudgetMs",
        'targetURL = "https://',
    ):
        if forbidden in monitor_source:
            violations.append(
                Violation(
                    monitor,
                    f"automatic monitor must not restore business-host HTTP probing: {forbidden}",
                )
            )
    for token in (
        "scheduleRoutePlanSnapshotInstall",
        "core.build(snapshot,",
        "installer.installForOwner(built.canonicalPayload, built.expectation, ownerEpoch)",
        "!built.sourceStateVersion.covers(snapshot.stateVersion)",
        "fresh.stateVersion != built.sourceStateVersion",
        "built.configurationRevision != snapshot.configurationRevision",
        "built.planningNetworkContext != plannedNetwork",
    ):
        if token not in monitor_source:
            violations.append(
                Violation(
                    monitor,
                    f"runtime monitor omitted source-bound snapshot install fence: {token}",
                )
            )
    vpn_service = repository / (
        "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/NetpilotVpnService.kt"
    )
    vpn_service_source = vpn_service.read_text(encoding="utf-8") if vpn_service.exists() else ""
    for token, detail in (
        (
            "AndroidRuntimeProbeEnvironmentProvider",
            "production runtime monitor must fence probes by current network and power state",
        ),
        (
            "routePlanSnapshotCore = AndroidProductionRuntimeCorePorts",
            "production runtime monitor omitted Core RoutePlanSnapshot source",
        ),
        (
            "routePlanSnapshotInstaller = AndroidMihomoRoutePlanSnapshotInstaller()",
            "production runtime monitor omitted atomic native RoutePlanSnapshot installer",
        ),
    ):
        if token not in vpn_service_source:
            violations.append(Violation(vpn_service, detail))

    for relative in DATA_PLANE_ROOTS:
        root = repository / relative
        for path in _production_files(root):
            source = path.read_text(encoding="utf-8")
            for policy_id in BUILT_IN_POLICY_IDS:
                if policy_id in source:
                    violations.append(
                        Violation(
                            path,
                            f"data plane must not branch on built-in policy ID {policy_id}",
                        )
                    )

    for debt in LEGACY_DEBTS:
        path = repository / debt.path
        count = path.read_text(encoding="utf-8").count(debt.needle) if path.exists() else 0
        if count != debt.expected_count:
            violations.append(
                Violation(
                    path,
                    f"legacy adaptive-routing debt {debt.name} must occur exactly "
                    f"{debt.expected_count} time(s), found {count}; AR0 debt may shrink only through "
                    "an explicit gate update and must never expand",
                )
            )

    for relative, token in (
        ("internal/compiler/mihomo/compiler.go", 'add("decision_cache"'),
        ("internal/appservice/runtime_reporting.go", "ExecutableRouteChanged: decisionCacheChanged"),
        ("internal/compiler/mihomo/compiler.go", "DecisionCache []model.DecisionCache"),
        ("internal/compiler/mihomo/compiler.go", "ApplyCache bool"),
        (
            "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/AndroidMainActivityComposition.kt",
            "coreRuntimeCommitStager.stage(commit)",
        ),
    ):
        path = repository / relative
        if path.exists() and token in path.read_text(encoding="utf-8"):
            violations.append(
                Violation(
                    path,
                    f"AR5 retired dynamic DecisionCache execution path was restored: {token}",
                )
            )

    effect_router = repository / (
        "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
        "AndroidAdaptiveRoutingEffectRouter.kt"
    )
    effect_router_source = effect_router.read_text(encoding="utf-8") if effect_router.exists() else ""
    for token in (
        "class AndroidAdaptiveRoutingEffectRouter(",
        "candidate.configHash != applied.descriptor.sha256",
        "candidate.effectiveSmartRouting != applied.descriptor.smartRouting",
        "routePlanRefresh.request(profileID, candidate.sourceStateVersion)",
        "artifactReload.stage(commit)",
    ):
        if token not in effect_router_source:
            violations.append(
                Violation(
                    effect_router,
                    f"typed artifact-vs-route effect router omitted invariant: {token}",
                )
            )

    main_activity_composition = repository / (
        "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
        "AndroidMainActivityComposition.kt"
    )
    main_activity_source = (
        main_activity_composition.read_text(encoding="utf-8")
        if main_activity_composition.exists()
        else ""
    )
    if "adaptiveRoutingEffectRouter.route(commit)" not in main_activity_source:
        violations.append(
            Violation(
                main_activity_composition,
                "runtime mutations must use the typed artifact-vs-route effect router",
            )
        )

    process_scanner = repository / (
        "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
        "AndroidCoreRuntimeSnapshotReconcile.kt"
    )
    process_scanner_source = (
        process_scanner.read_text(encoding="utf-8") if process_scanner.exists() else ""
    )
    for token in (
        "AndroidCoreExecutableArtifactSnapshotPort",
        "AndroidCoreRuntimeProcessStartScanNoOpReason.ExecutableConfigUnchanged",
        "candidate.configHash != applied.descriptor.sha256",
    ):
        if token not in process_scanner_source:
            violations.append(
                Violation(
                    process_scanner,
                    f"process recovery still confuses Core generation with executable config: {token}",
                )
            )

    expiry_coordinator = repository / (
        "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
        "AndroidDecisionCacheExpiryCoordinator.kt"
    )
    expiry_source = expiry_coordinator.read_text(encoding="utf-8") if expiry_coordinator.exists() else ""
    for token in (
        "AndroidRoutePlanSnapshotRefreshPort",
        "refreshRequired && routePlanRefresh.request(",
        "!currentActive.appliedStateVersion.sameLineage(evidence.stateVersion)",
    ):
        if token not in expiry_source:
            violations.append(
                Violation(
                    expiry_coordinator,
                    f"decision-cache expiry omitted route-only/fork split: {token}",
                )
            )
    if expiry_source.count("snapshotStager.stage(") != 1:
        violations.append(
            Violation(
                expiry_coordinator,
                "decision-cache expiry may stage a Host snapshot only for the one lineage-fork path",
            )
        )

    process_composition = repository / (
        "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
        "AndroidPlatformStateProcessRuntime.kt"
    )
    process_composition_source = (
        process_composition.read_text(encoding="utf-8") if process_composition.exists() else ""
    )
    for token in (
        "processStartCoreArtifactSnapshot = AndroidPreparedCoreExecutableArtifactSnapshotPort(",
        "coreExecutableArtifactSnapshot = processStartCoreArtifactSnapshot",
    ):
        if token not in process_composition_source:
            violations.append(
                Violation(
                    process_composition,
                    f"production recovery omitted exact executable artifact projection: {token}",
                )
            )

    path_probe_ports = repository / (
        "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/AndroidPathProbePorts.kt"
    )
    path_probe_source = path_probe_ports.read_text(encoding="utf-8") if path_probe_ports.exists() else ""
    if "!routePlanRefresh.request(" not in path_probe_source:
        violations.append(
            Violation(
                path_probe_ports,
                "manual metric evidence omitted RoutePlanSnapshot refresh consequence",
            )
        )

    violations.extend(_tls_hello_race_violations(repository))

    route_dial = repository / "third_party/mihomo/tunnel/route_dial.go"
    route_dial_source = route_dial.read_text(encoding="utf-8") if route_dial.exists() else ""
    for token in (
        "func dialTCPRoutePlan(",
        "results := make(chan tcpRouteDialResult, 2)",
        "time.NewTimer(time.Duration(metadata.RoutePlanHedgeDelayMS)",
        "startSecondary()",
        "routePlanFallbackProxies(metadata, primary, secondary)",
        "func completeTCPRouteHandshake(",
        "remote.Write(peekBytes)",
    ):
        if token not in route_dial_source:
            violations.append(
                Violation(
                    route_dial,
                    f"AR6 bounded pre-handshake executor omitted invariant: {token}",
                )
            )
    if route_dial_source.count("remote.Write(peekBytes)") != 1:
        violations.append(
            Violation(
                route_dial,
                "business bytes must have exactly one post-winner write point",
            )
        )

    mihomo_tunnel = repository / "third_party/mihomo/tunnel/tunnel.go"
    mihomo_tunnel_source = mihomo_tunnel.read_text(encoding="utf-8") if mihomo_tunnel.exists() else ""
    dial_call = mihomo_tunnel_source.find("dialTCPRoutePlan(")
    handshake_call = mihomo_tunnel_source.find("completeTCPRouteHandshake(")
    if dial_call < 0 or handshake_call <= dial_call:
        violations.append(
            Violation(
                mihomo_tunnel,
                "Mihomo must choose one route dial winner before the sole business-byte handshake",
            )
        )
    if "RememberClosedInfo" not in mihomo_tunnel_source:
        violations.append(
            Violation(
                mihomo_tunnel,
                "all-candidate pre-connect failure omitted bounded terminal feedback",
            )
        )

    route_resolution_source = (
        repository / "third_party/mihomo/tunnel/route_resolution.go"
    ).read_text(encoding="utf-8")
    for token in (
        "SecondaryAdapter",
        "FallbackAdapters",
        "metadata.NetWork != C.TCP",
        "metadata.RoutePlanSecondaryAdapter = selection.SecondaryAdapter",
    ):
        if token not in route_resolution_source:
            violations.append(
                Violation(
                    repository / "third_party/mihomo/tunnel/route_resolution.go",
                    f"RoutePlan selector omitted TCP-only candidate fence: {token}",
                )
            )

    for path in _production_files(repository / "internal/appservice"):
        if "switch policy.Strategy" in path.read_text(encoding="utf-8"):
            violations.append(
                Violation(
                    path,
                    "legacy strategy branch would reintroduce a second production ranker",
                )
            )
    legacy_adapter = repository / "internal/appservice/legacy_rank_adapter.go"
    legacy_adapter_source = (
        legacy_adapter.read_text(encoding="utf-8") if legacy_adapter.exists() else ""
    )
    decision_engine = repository / "internal/appservice/decision_engine.go"
    decision_source = decision_engine.read_text(encoding="utf-8") if decision_engine.exists() else ""
    if legacy_adapter_source.count("routing.Rank(") != 1 or (
        "return rankLegacyDecisionPath(" not in decision_source
    ):
        violations.append(
            Violation(
                legacy_adapter,
                "temporary DecisionCache projection must delegate to the same routing.Rank",
            )
        )

    presentation_owner = repository / "internal/appservice/adaptive_routing_presentation.go"
    presentation_source = (
        presentation_owner.read_text(encoding="utf-8") if presentation_owner.exists() else ""
    )
    for token in (
        "func populateAdaptiveRoutingPresentation(",
        "runtimeCanonicalPolicy(profile, graph, policy, nil)",
        "routing.CanonicalPolicySHA256(",
        "policycatalog.ResolveMigrationTarget(",
        "AdaptiveRoutingMigrationPreviewRequired",
    ):
        if token not in presentation_source:
            violations.append(
                Violation(
                    presentation_owner,
                    f"AR7 Core-owned policy presentation/migration omitted invariant: {token}",
                )
            )

    policy_catalog = repository / "internal/policycatalog/catalog.go"
    policy_catalog_source = (
        policy_catalog.read_text(encoding="utf-8") if policy_catalog.exists() else ""
    )
    for token in (
        "LegacyBuiltInPolicyModelVersion  uint32 = 1",
        "CurrentBuiltInPolicyModelVersion uint32 = 2",
        "func ResolveMigrationTarget(",
        "SelectedProxyPath",
    ):
        if token not in policy_catalog_source:
            violations.append(
                Violation(
                    policy_catalog,
                    f"AR7 explicit built-in migration omitted invariant: {token}",
                )
            )

    read_models = repository / "contracts/netpilot/v1/read_models.proto"
    read_models_source = read_models.read_text(encoding="utf-8") if read_models.exists() else ""
    for token in (
        "message AdaptiveRoutingPolicySummary",
        "message AdaptiveRoutingMigrationPreview",
        "message AdaptiveRoutePlanStatus",
        "message AdaptiveRoutePlanOutcome",
        "AdaptiveRoutePlanRefreshState adaptive_route_plan_refresh_state = 19;",
    ):
        if token not in read_models_source:
            violations.append(
                Violation(read_models, f"AR7 typed UI read model omitted invariant: {token}")
            )

    route_status_tokens = (
        "*RoutePlanSnapshotDefaultStatus",
        "DefaultEntryAbsent",
        "CatalogIdentitySHA256",
        "TemplateCount",
        "TargetPlanCount",
        "routePlanSnapshotDefaultStatus(snapshot.DefaultEntry)",
        "ProfileContentSHA256",
        "SourcePlanCount",
    )
    for token in route_status_tokens:
        if token not in mobile_snapshot_source:
            violations.append(
                Violation(
                    mobile_snapshot_owner,
                    f"AR7 native RoutePlan status omitted explainability field: {token}",
                )
            )

    flutter_presentation = repository / "ui/flutter/lib/home/adaptive_routing_presentation.dart"
    flutter_presentation_source = (
        flutter_presentation.read_text(encoding="utf-8")
        if flutter_presentation.exists()
        else ""
    )
    for token in (
        "AdaptiveRoutingConclusion.usingAvailablePath",
        "AdaptiveRoutingConclusion.noEligiblePath",
        "routePlan.canonicalPolicySha256 == policy.canonicalPolicySha256",
        "currentOutcome.failedCandidateCount > 0",
        "AdaptiveRoutingRouteSummary",
        "!presentation.desiredMatchesInstalled",
        "presentation.lastOutcome",
    ):
        if token not in flutter_presentation_source:
            violations.append(
                Violation(
                    flutter_presentation,
                    f"AR7 user conclusion omitted authoritative RoutePlan fence: {token}",
                )
            )

    simple_home = repository / "ui/flutter/lib/home/simple_home_page.dart"
    if simple_home.exists():
        simple_home_source = simple_home.read_text(encoding="utf-8")
        for token in (
            "adaptiveRoutingRouteSummary(t, adaptive)",
            "simpleHomeRouteSummarySemanticsIdentifier",
        ):
            if token not in simple_home_source:
                violations.append(
                    Violation(
                        simple_home,
                        f"ordinary home omitted authoritative RoutePlan summary: {token}",
                    )
                )
        for token in ("availablePaths.first", "candidatePaths.first"):
            if token in simple_home_source:
                violations.append(
                    Violation(
                        simple_home,
                        f"ordinary home must not guess a route from a candidate list: {token}",
                    )
                )

    flutter_status_card = repository / "ui/flutter/lib/home/adaptive_routing_status_card.dart"
    flutter_status_source = (
        flutter_status_card.read_text(encoding="utf-8") if flutter_status_card.exists() else ""
    )
    for token in (
        "adaptiveRoutingStatusSemanticsIdentifier",
        "adaptiveRoutingMigrationSemanticsIdentifier",
        "adaptiveRoutingDetailsSemanticsIdentifier",
        "presentation.routePlan",
    ):
        if token not in flutter_status_source:
            violations.append(
                Violation(
                    flutter_status_card,
                    f"AR7 progressive-disclosure UI omitted invariant: {token}",
                )
            )
    for forbidden in ("PolicyWeights", "RuntimeStrategy", "switch (policy.strategy"):
        if forbidden in flutter_status_source:
            violations.append(
                Violation(
                    flutter_status_card,
                    f"Flutter must render Core policy projection, not duplicate policy parameters: {forbidden}",
                )
            )

    home_runtime_actions = repository / "ui/flutter/lib/home/home_controller_runtime_actions.dart"
    home_runtime_source = (
        home_runtime_actions.read_text(encoding="utf-8")
        if home_runtime_actions.exists()
        else ""
    )
    for token in (
        "migrateAdaptiveRoutingPolicy(",
        "preview.behaviorEquivalent",
        "_routingPolicyEditOwnerMatches(owner)",
        "selectedProxyPath: preview.selectedProxyPath",
        "await selectBuiltInPolicy(",
    ):
        if token not in home_runtime_source:
            violations.append(
                Violation(
                    home_runtime_actions,
                    f"AR7 migration UI omitted fenced atomic selection: {token}",
                )
            )

    flutter_control_client = repository / "ui/flutter/lib/bridge/control_v1_client.dart"
    flutter_control_source = (
        flutter_control_client.read_text(encoding="utf-8")
        if flutter_control_client.exists()
        else ""
    )
    if not re.search(
        r"id:\s*'smart-balanced-v1',\s*version:\s*2,",
        flutter_control_source,
        re.DOTALL,
    ):
        violations.append(
            Violation(
                flutter_control_client,
                "new Profile creation must select the current v2 model, not create new migration debt",
            )
        )

    rule_explanation = repository / "ui/flutter/lib/diagnostics/rule_explanation.dart"
    rule_explanation_source = (
        rule_explanation.read_text(encoding="utf-8") if rule_explanation.exists() else ""
    )
    if "layer: RuleExplanationLayer.decisionCache" in rule_explanation_source:
        violations.append(
            Violation(
                rule_explanation,
                "AR7 explanation must not present path-learning records as executable route authority",
            )
        )
    for token in (
        "canonical RoutePlan selects a path for each new connection",
        "selectedPath: null",
    ):
        if token not in rule_explanation_source:
            violations.append(
                Violation(
                    rule_explanation,
                    f"AR7 explanation omitted non-invented RoutePlan state: {token}",
                )
            )

    effective_stack = repository / "ui/flutter/lib/diagnostics/effective_rule_stack.dart"
    if effective_stack.exists():
        effective_stack_source = effective_stack.read_text(encoding="utf-8")
        for token in (
            "EffectiveLayerKey.decisionCache",
            "key: EffectiveLayerKey.decisionCache",
            "config.decisionCache.length",
        ):
            if token in effective_stack_source:
                violations.append(
                    Violation(
                        effective_stack,
                        "path-learning records must not return to the executable rule stack",
                    )
                )
                break

    return violations


def main() -> int:
    violations = check()
    if violations:
        print("adaptive_routing_architecture_status=failed", file=sys.stderr)
        for violation in violations:
            print(violation.render(REPOSITORY), file=sys.stderr)
        return 1
    print("adaptive_routing_architecture_status=passed")
    print("adaptive_routing_production_planner=PlanRuntimePath")
    print(f"adaptive_routing_legacy_debt_count={len(LEGACY_DEBTS)}")
    print("adaptive_routing_data_plane_policy_ids=absent")
    print("adaptive_routing_canonical_model_owner=internal/routing")
    print("adaptive_routing_rank_owner=internal/routing.Rank")
    print("adaptive_routing_rule_constraint_owner=internal/routing.ResolveRuleConstraint")
    print("adaptive_routing_mihomo_rule_resolution_seam=tunnel.resolveMetadata")
    print("adaptive_routing_probe_owner=mobile/mihomo.ConnectProbePathsJSON")
    print("adaptive_routing_snapshot_owner=internal/routing.RoutePlanSnapshot")
    print("adaptive_routing_snapshot_install_owner=mobile/mihomo.InstallRoutePlanSnapshotJSON")
    print("adaptive_routing_snapshot_planner=appservice.BuildRuntimeRoutePlanSnapshot")
    print("adaptive_routing_selector=mobile/mihomo.selectInstalledRoutePlan")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
