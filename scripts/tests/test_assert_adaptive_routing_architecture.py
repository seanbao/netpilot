from pathlib import Path
import tempfile
import unittest

from scripts.assert_adaptive_routing_architecture import check


REPOSITORY = Path(__file__).resolve().parents[2]


class AdaptiveRoutingArchitectureTest(unittest.TestCase):
    def test_current_repository_has_one_planner_and_only_registered_legacy_debt(self) -> None:
        self.assertEqual([], check(REPOSITORY))

    def test_minimal_fixture_matches_current_composition_and_terminal_gates(self) -> None:
        with self.fixture() as root:
            # The mutation fixture intentionally omits unrelated lifecycle/UI contracts.
            # Prove its updated composition/resolution gates are green before mutations.
            focused_paths = {
                "internal/appservice/runtime_route_plan_snapshot.go",
                "internal/appservice/enhancement_runtime_binding.go",
                "third_party/mihomo/tunnel/route_dial.go",
                "third_party/mihomo/tunnel/route_scoped_tls_race.go",
                "third_party/mihomo/tunnel/route_scoped_plain_race.go",
                "third_party/mihomo/tunnel/route_scoped_tls_hello.go",
                "third_party/mihomo/tunnel/tunnel.go",
                "third_party/mihomo/tunnel/route_resolution.go",
            }
            self.assertEqual([], [
                item for item in check(root)
                if item.path.relative_to(root).as_posix() in focused_paths
            ])

    def test_tls_hello_race_rejects_unsafe_mutations(self) -> None:
        tunnel = "third_party/mihomo/tunnel/"
        for label, relative, before, after, message in (
            ("arbitrary slice", tunnel + "route_scoped_tls_race.go", "hello *sealedClientHello) error",
             "hello []byte) error", "only a sealed ClientHello"),
            ("arbitrary write", tunnel + "route_scoped_tls_race.go", "socket.Write([]byte(hello.wire))",
             "socket.Write(arbitrary)", "only a sealed ClientHello"),
            ("second writer", tunnel + "route_dial.go", "remote.Write(peekBytes)",
             "remote.Write(peekBytes); remote.Write(other)", "unreviewed general writer"),
            ("send application bytes", tunnel + "route_scoped_background.go", "state := client.ConnectionState()",
             "client.Write(payload)\nstate := client.ConnectionState()", "unreviewed general writer"),
            ("unbounded TLS", tunnel + "route_scoped_background.go", "8<<10-c.upload", "1<<30", "bounded verified handshake"),
            ("untrusted certificate", tunnel + "route_scoped_background.go", "ServerName: name",
             "ServerName: name, InsecureSkipVerify: true", "bounded verified handshake"),
            ("replace system trust", tunnel + "route_scoped_background.go", "roots, err := x509.SystemCertPool()",
             "roots, err := injectedPool()", "bounded verified handshake"),
            ("skip pair grant", tunnel + "route_scoped_background.go", "!job.ClaimBackgroundPair(ctx, f, original, other)",
             "false", "bounded verified handshake"),
            ("arbitrary peer", tunnel + "route_scoped_background.go", "f.metadata.WithFixedDialAddress(ip)",
             "previous.Clone()", "bounded verified handshake"),
            ("reuse general writer", tunnel + "route_scoped_tls_race.go", "if err = writeSealedClientHello",
             "completeTCPRouteHandshake(inbound, socket, peek)\n if err = writeSealedClientHello", "one post-dial caller"),
            ("second constructor", tunnel + "route_scoped_tls_race.go", "type scopedTLSRace struct",
             "var forged = &sealedClientHello{wire: payload}\ntype scopedTLSRace struct", "only full wire inspection"),
            ("replace sealed wire", tunnel + "route_scoped_tls_race.go", "deadline, _ := ctx.Deadline()",
             "hello.wire = arbitrary\n deadline, _ := ctx.Deadline()", "only full wire inspection"),
            ("extend inspection deadline", tunnel + "route_scoped_tls_hello.go", "c.SetReadDeadline(deadline)",
             "c.SetReadDeadline(time.Now().Add(tlsHelloInspectionBudget))", "shared inspection deadline"),
            ("read after budget", tunnel + "route_scoped_tls_hello.go", "if !buffered && !time.Now().Before(deadline)",
             "if false", "shared inspection deadline"),
            ("late read success", tunnel + "route_scoped_tls_hello.go", "if err != nil || !buffered && !time.Now().Before(deadline)",
             "if err != nil", "shared inspection deadline"),
            ("seal incomplete record", tunnel + "route_scoped_tls_hello.go", "if record == nil {",
             "if false {", "only full wire inspection"),
            ("accept trailing records", tunnel + "route_scoped_tls_hello.go", "if c.Buffered() != size {",
             "if false {", "only full wire inspection"),
            ("wait for unbuffered continuation", tunnel + "route_scoped_tls_hello.go", "peekBytes(c.Buffered())",
             "peekBytes(c.Buffered()+1)", "only full wire inspection"),
            ("skip wire limit", tunnel + "route_scoped_tls_hello.go", "len(wire) >= capacity",
             "false", "only full wire inspection"),
            ("accept non-handshake continuation", tunnel + "route_scoped_tls_hello.go", "!bytes.Equal(tail[:3], wire[:3])",
             "false", "only full wire inspection"),
            ("ignore declared fragment size", tunnel + "route_scoped_tls_hello.go", "size > len(tail)-5",
             "false", "only full wire inspection"),
            ("allow additional handshake", tunnel + "route_scoped_tls_hello.go", "clientHelloLength(msg) != len(msg)",
             "false", "only full wire inspection"),
            ("repeat sealed write", tunnel + "route_scoped_tls_race.go", "if err = writeSealedClientHello",
             "writeSealedClientHello(ctx, a, socket, hello)\n if err = writeSealedClientHello", "only once"),
            ("missing native hedge", tunnel + "route_scoped_tcp_sequence.go", "case !primary.execution.facts.Hedge:",
             "case false:", "winning grant Hedge"),
            ("missing core hedge", "internal/appservice/enhancement_target_selection.go",
             "!p.lease.private.binding.allowsTLSHelloRace(", "p.lease.private.binding.allowsTLSHelloRace(", "winning grant Hedge"),
            ("foreign timing", tunnel + "route_scoped_tls_comparison.go",
             "!isRouteScopedCoreTicket(t)", "false", "sibling timing"),
            ("unlimited transport pilot", tunnel + "route_scoped_tls_comparison.go",
             "!transportPilotBudget.take(time.Since(siblingPilotStart))", "false", "sibling timing"),
            ("untrusted transport pilot", tunnel + "route_scoped_tls_comparison.go",
             "link.TransportTLSOpening(); proposed {", "link.TransportTLSOpening(); true {", "sibling timing"),
            ("unbounded transport delay", tunnel + "route_scoped_tls_comparison.go",
             "2 * scopedTLSOpeningDelay", "2 * time.Second", "sibling timing"),
            ("unlimited pilot", tunnel + "route_scoped_tls_comparison.go",
             "!siblingPilotBudget.take(time.Since(siblingPilotStart))", "false", "sibling timing"),
            ("all timers", tunnel + "route_scoped_tls_comparison.go",
             "r.stagger != scopedTLSOpeningDelay", "false", "sibling timing"),
            ("ignored pilot", tunnel + "route_scoped_tls_race.go",
             "timer := time.NewTimer(delay)", "timer := time.NewTimer(siblingOpeningDelay)", "sibling timing"),
            ("probe as hedge", "internal/appservice/enhancement_runtime_binding.go", "*b.Permissions.Hedge",
             "*b.Permissions.ActiveProbe", "winning grant Hedge"),
            ("unbounded plain openings", tunnel + "route_scoped_plain_race.go",
             "r.actors[:2:2]", "r.actors", "plain TCP"),
            ("lazy plain opening", tunnel + "route_scoped_plain_race.go",
             "N.NeedHandshake(socket)", "false", "plain TCP"),
            ("fabricated connect", tunnel + "route_scoped_plain_race.go",
             "r.receipt.BoundTo(p, p.attemptID.Load())", "true", "plain TCP"),
            ("unverified VLESS challenger", tunnel + "route_scoped_plain_race.go",
             "index != 0 || !p.execution.original", "false", "plain TCP"),
            ("missing plain authorization", tunnel + "route_scoped_plain_race.go",
             "if release == nil", "if false", "plain TCP"),
            ("early plain handoff", tunnel + "route_scoped_tls_race.go",
             "winner = earliestVerifiedHello(result.attempt, attempts)",
             "winner = earliestVerifiedHello(result.attempt, attempts)\n r.promoteReady(winner, attempts)",
             "plain TCP"),
            ("hy2 premature payload", "third_party/mihomo/adapter/outbound/hysteria2_response.go",
             "c.Write(nil)", "c.Write(payload)", "Hysteria2 setup"),
            ("hy2 negative", "third_party/mihomo/adapter/outbound/hysteria2_response.go",
             "completeHysteria2Response(c.hysteria2ResponseStream, 0)", "true", "Hysteria2 setup"),
            ("hy2 incomplete", "third_party/mihomo/adapter/outbound/hysteria2_response.go",
             "return peek(offset)", "return true", "Hysteria2 setup"),
            ("hy2 reused authority", tunnel + "route_scoped_plain_race.go",
             "!a.hysteriaStarted.CompareAndSwap(false, true)", "false", "Hysteria2 setup"),
            ("publish before cleanup", tunnel + "route_scoped_tls_race.go",
             "winner = earliestVerifiedHello(result.attempt, attempts)",
             "winner = earliestVerifiedHello(result.attempt, attempts)\n inbound.Write(winner.response.wire)",
             "before publication"),
            ("ignore close error", tunnel + "route_scoped_tls_race.go", "a != winner && a.stopAndJoin() != nil",
             "a != winner && false", "before publication"),
            ("resume after partial failure", tunnel + "route_scoped_tls_race.go", "failed == len(r.actors)",
             "failed > 0", "before publication"),
            ("skip worker join", tunnel + "route_scoped_tls_race.go", "<-a.done", "// skip join", "before publication"),
        ):
            with self.subTest(label=label), self.fixture() as root:
                path = root / relative
                source = path.read_text(encoding="utf-8")
                self.assertIn(before, source)
                path.write_text(source.replace(before, after, 1), encoding="utf-8")
                self.assertTrue(any(message in v.detail for v in check(root)))

    def test_second_production_planner_is_rejected(self) -> None:
        with self.fixture() as root:
            self.write(
                root,
                "internal/appservice/another_plan.go",
                "package appservice\nfunc PlanRuntimePath() {}\n",
            )
            violations = check(root)
            self.assertTrue(
                any("exactly one production PlanRuntimePath owner" in item.detail for item in violations)
            )

    def test_data_plane_cannot_branch_on_builtin_policy_identity(self) -> None:
        with self.fixture() as root:
            self.write(
                root,
                "mobile/mihomo/selector.go",
                'package mihomo\nconst selected = "smart-balanced-v1"\n',
            )
            violations = check(root)
            self.assertTrue(any("must not branch on built-in policy ID" in item.detail for item in violations))

    def test_legacy_strategy_or_reload_debt_cannot_expand(self) -> None:
        with self.fixture() as root:
            path = root / "internal/appservice/decision_engine.go"
            path.write_text(
                path.read_text(encoding="utf-8") + "\nfunc second() { switch policy.Strategy { } }\n",
                encoding="utf-8",
            )
            violations = check(root)
            self.assertTrue(any("legacy strategy branch" in item.detail for item in violations))

    def test_second_canonical_compiler_or_strategy_field_is_rejected(self) -> None:
        with self.fixture() as root:
            self.write(
                root,
                "internal/routing/second.go",
                "package routing\nfunc CompileCanonicalPolicy() {}\n",
            )
            types = root / "internal/routing/types.go"
            types.write_text(
                types.read_text(encoding="utf-8").replace(
                    "type CanonicalPolicySpec struct {",
                    "type CanonicalPolicySpec struct {\nStrategy string",
                ),
                encoding="utf-8",
            )
            violations = check(root)
            self.assertTrue(any("exactly one production CompileCanonicalPolicy" in item.detail for item in violations))
            self.assertTrue(any("never built-in identity, mode, or strategy" in item.detail for item in violations))

    def test_canonical_policy_cannot_drop_boundary_scope_or_enforcement(self) -> None:
        with self.fixture() as root:
            types = root / "internal/routing/types.go"
            types.write_text(
                types.read_text(encoding="utf-8")
                .replace("AdaptiveScope string; ", "")
                .replace("EnforcementMode string; ", ""),
                encoding="utf-8",
            )
            violations = check(root)
            self.assertTrue(any("must retain boundary-aware field AdaptiveScope" in item.detail for item in violations))
            self.assertTrue(any("must retain boundary-aware field EnforcementMode" in item.detail for item in violations))

    def test_second_rank_or_strategy_branch_in_rank_is_rejected(self) -> None:
        with self.fixture() as root:
            self.write(root, "internal/routing/second_rank.go", "package routing\nfunc Rank() {}\n")
            rank = root / "internal/routing/rank.go"
            rank.write_text(
                rank.read_text(encoding="utf-8") + "\nfunc bad() { switch value.Strategy {} }\n",
                encoding="utf-8",
            )
            violations = check(root)
            self.assertTrue(any("exactly one production Rank owner" in item.detail for item in violations))
            self.assertTrue(any("never branch on strategy" in item.detail for item in violations))

    def test_second_constraint_owner_or_ignore_all_rules_scope_is_rejected(self) -> None:
        with self.fixture() as root:
            self.write(
                root,
                "internal/routing/second_constraint.go",
                'package routing\nfunc ResolveRuleConstraint() {}\nconst scope = "ignore_all_rules"\n',
            )
            violations = check(root)
            self.assertTrue(any("exactly one production ResolveRuleConstraint owner" in item.detail for item in violations))
            self.assertTrue(any("must not expose a scope that ignores rule constraints" in item.detail for item in violations))

    def test_mihomo_rule_resolution_has_one_observation_only_owner(self) -> None:
        with self.fixture() as root:
            self.write(
                root,
                "third_party/mihomo/tunnel/second_resolution.go",
                "package tunnel\nfunc publishRouteResolution() { DialContext() }\n",
            )
            violations = check(root)
            self.assertTrue(any("exactly one typed publishRouteResolution owner" in item.detail for item in violations))

            second = root / "third_party/mihomo/tunnel/second_resolution.go"
            second.unlink()
            tunnel = root / "third_party/mihomo/tunnel/tunnel.go"
            tunnel.write_text(
                tunnel.read_text(encoding="utf-8").replace(
                    "proxy = applyRouteResolutionSelection(metadata, proxy, resolution)",
                    "proxy = applyRouteResolutionSelection(metadata, proxy, resolution)\n"
                    "proxy = applyRouteResolutionSelection(metadata, proxy, resolution)",
                ),
                encoding="utf-8",
            )
            violations = check(root)
            self.assertTrue(any("published only at the two terminal paths" in item.detail for item in violations))

    def test_real_core_snapshot_cannot_drop_or_duplicate_composition_stage(self) -> None:
        relative = "internal/appservice/runtime_route_plan_snapshot.go"
        source = (REPOSITORY / relative).read_text(encoding="utf-8")
        for token in (
            "routing.RouteEnforcementEnforce", "routing.ResolveRuleConstraint(",
            "routing.Rank(", "routing.BuildRoutePlanSnapshot(",
        ):
            self.assertEqual(1, source.count(token))
            for replacement in ("retired.stage", token + "\n" + token):
                with self.subTest(stage=token, replacement=replacement), self.fixture() as root:
                    self.write(root, relative, source.replace(token, replacement, 1))
                    violations = check(root)
                    self.assertTrue(any(
                        f"stage count differs for {token}: want 1" in item.detail
                        for item in violations
                    ))

    def test_real_core_snapshot_comment_cannot_substitute_for_rank(self) -> None:
        relative = "internal/appservice/runtime_route_plan_snapshot.go"
        source = (REPOSITORY / relative).read_text(encoding="utf-8")
        with self.fixture() as root:
            self.write(root, relative, source.replace("routing.Rank(", "retired.Rank(", 1) + "\n// routing.Rank(\n")
            self.assertTrue(any(
                "stage count differs for routing.Rank(: want 1" in item.detail for item in check(root)
            ))

    def test_real_resolution_rejects_extra_or_nonterminal_publication(self) -> None:
        relative = "third_party/mihomo/tunnel/tunnel.go"
        source = (REPOSITORY / relative).read_text(encoding="utf-8")
        normal_publish = 'resolution := publishRouteResolution(metadata, proxy.Name(), rule, currentMode, "")'
        normal_selector = "applyRouteResolutionSelectionWithNativeRulesContext(ctx, metadata, proxy, resolution, helper)"
        special_selector = "applyRouteResolutionSelection(metadata, proxy, resolution)"
        self.assertEqual(1, source.count(normal_selector))
        self.assertEqual(1, source.count(special_selector))
        mutations = {
            "extra publish": source.replace(normal_publish, normal_publish + "\n" + normal_publish, 1),
            # Keep two calls, but move the ordinary publication out of its error/non-null guard.
            "unguarded terminal": source.replace(
                "if err == nil && proxy != nil {\n\t\tbindMatchedRuleAuthority(metadata, matchAuthority)\n\t\t" + normal_publish,
                normal_publish + "\n\tif err == nil && proxy != nil {\n\t\tbindMatchedRuleAuthority(metadata, matchAuthority)",
                1,
            ),
            "after terminal": source.replace(
                normal_publish,
                'resolution := newRouteResolution(metadata, proxy.Name(), rule, currentMode, "")',
                1,
            ) + "\nfunc wrongOwner() { " + normal_publish + " }\n",
            "wrong terminal selector": source.replace(
                normal_selector,
                special_selector,
                1,
            ),
            "swapped terminal selectors": source.replace(normal_selector, "SWAP_SELECTOR", 1)
                .replace(special_selector, normal_selector, 1).replace("SWAP_SELECTOR", special_selector, 1),
            "synthetic original match": source.replace("proxy, rule, err = match(metadata, helper)", "proxy, rule, err = syntheticMatch(metadata, helper)", 1),
            "early outbound dial": source.replace("clearMatchedRuleAuthority(metadata)", "DialContext(metadata)\n\tclearMatchedRuleAuthority(metadata)", 1),
        }
        for name, mutated in mutations.items():
            self.assertNotEqual(source, mutated, name)
            if name in ("unguarded terminal", "after terminal", "swapped terminal selectors"):
                self.assertEqual(2, mutated.count("publishRouteResolution("), name)
            if name == "swapped terminal selectors":
                self.assertEqual(1, mutated.count("applyRouteResolutionSelection("))
                self.assertEqual(1, mutated.count("applyRouteResolutionSelectionWithNativeRulesContext("))
            with self.subTest(mutation=name), self.fixture() as root:
                self.write(root, relative, mutated)
                self.assertTrue(any(
                    "published only at the two terminal paths" in item.detail for item in check(root)
                ))

    def test_actual_target_observer_is_only_the_exact_ordinary_terminal_match(self) -> None:
        relative = "third_party/mihomo/tunnel/tunnel.go"
        source = (REPOSITORY / relative).read_text(encoding="utf-8")
        observer = "observeActualTargetMatch(metadata, proxy, rule, resolution)"
        publish = 'resolution := publishRouteResolution(metadata, proxy.Name(), rule, currentMode, "")'
        selector = "proxy = applyRouteResolutionSelectionWithNativeRulesContext(ctx, metadata, proxy, resolution, helper)"
        self.assertEqual(1, source.count(selector))
        mutations = {
            "missing observer": source.replace(observer, "retiredObserver(metadata)", 1),
            "duplicate observer": source.replace(observer, observer + "\n" + observer, 1),
            "before publication": source.replace("observed = " + observer, "", 1).replace(
                publish, "observed = " + observer + "\n" + publish, 1,
            ),
            "after selector": source.replace("observed = " + observer, "", 1).replace(selector, selector + "\nobserved = " + observer, 1),
            "special proxy observation": source.replace(
                "proxy = applyRouteResolutionSelection(metadata, proxy, resolution)",
                observer + "\nproxy = applyRouteResolutionSelection(metadata, proxy, resolution)", 1,
            ),
            "synthetic metadata": source.replace(observer, "observeActualTargetMatch(syntheticMetadata, proxy, rule, resolution)", 1),
            "synthetic rule": source.replace(observer, "observeActualTargetMatch(metadata, proxy, syntheticRule, resolution)", 1),
            "asynchronous observation": source.replace(observer, "go " + observer, 1),
        }
        for name, mutated in mutations.items():
            self.assertNotEqual(source, mutated, name)
            with self.subTest(mutation=name), self.fixture() as root:
                self.write(root, relative, mutated)
                self.assertTrue(any(
                    "published only at the two terminal paths" in item.detail for item in check(root)
                ))

    def test_real_native_rule_match_cannot_lose_original_helper_or_active_lifetime(self) -> None:
        relative = "third_party/mihomo/tunnel/route_resolution.go"
        source = (REPOSITORY / relative).read_text(encoding="utf-8")
        mutations = {
            "different helper": source.replace("helper: helper,", "helper: C.RuleMatchHelper{},", 1),
            "different metadata": source.replace("rule.Match(ctx.metadata, ctx.helper)", "rule.Match(syntheticMetadata, ctx.helper)", 1),
            "missing real rule match": source.replace("rule.Match(ctx.metadata, ctx.helper)", "syntheticMatch(ctx.metadata, ctx.helper)", 1),
            "retained active context": source.replace("defer ctx.active.Store(false)", "defer retainContext(ctx)", 1),
            "missing active fence": source.replace("!ctx.active.Load()", "contextAlwaysCurrent", 2),
            "missing current authority fence": source.replace("!ruleauthority.IsCurrent(r.AuthoritySource)", "authorityAlwaysCurrent"),
            "asynchronous selector": source.replace("return applyRouteResolutionSelection(metadata, original, resolution)", "go applyRouteResolutionSelection(metadata, original, resolution)\nreturn original", 1),
        }
        for name, mutated in mutations.items():
            self.assertNotEqual(source, mutated, name)
            with self.subTest(mutation=name), self.fixture() as root:
                self.write(root, relative, mutated)
                self.assertTrue(any(
                    "synchronous preallocation selector" in item.detail for item in check(root)
                ))

    def test_duplicate_native_rule_wrapper_or_matcher_owner_is_rejected(self) -> None:
        definitions = {
            "applyRouteResolutionSelectionWithNativeRules": "func applyRouteResolutionSelectionWithNativeRules() {}",
            "MatchNativeRule": "func (r RouteResolution) MatchNativeRule() {}",
        }
        for symbol, definition in definitions.items():
            for relative in (
                "third_party/mihomo/tunnel/second_resolution.go",
                "third_party/mihomo/tunnel/route_resolution.go",
            ):
                with self.subTest(symbol=symbol, path=relative), self.fixture() as root:
                    path = root / relative
                    source = path.read_text(encoding="utf-8") if path.exists() else "package tunnel\n"
                    self.write(root, relative, source + "\n" + definition + "\n")
                    self.assertTrue(any(
                        f"exactly one typed {symbol} owner" in item.detail for item in check(root)
                    ))

    def test_contextual_wrappers_cannot_replace_parent_metadata_or_validation_lifetime(self) -> None:
        cases = {
            "third_party/mihomo/tunnel/tunnel.go": (
                ("resolveMetadataWithObservedTargetContext(ctx, metadata)",
                 "resolveMetadataWithObservedTargetContext(context.Background(), metadata)"),
                ("return resolveMetadataWithObservedTargetContext(context.Background(), metadata)",
                 "return resolveMetadataWithObservedTargetContext(context.Background(), syntheticMetadata)"),
                ("applyRouteResolutionSelectionWithNativeRulesContext(ctx, metadata, proxy, resolution, helper)",
                 "applyRouteResolutionSelectionWithNativeRulesContext(context.Background(), metadata, proxy, resolution, helper)"),
                ("if err = ctx.Err(); err != nil", "if err = syntheticContextErr(); err != nil"),
            ),
            "third_party/mihomo/tunnel/route_resolution.go": (
                ("return applyRouteResolutionSelectionWithNativeRulesContext(context.Background(), metadata, original, resolution, helper)",
                 "return applyRouteResolutionSelectionWithNativeRulesContext(context.Background(), syntheticMetadata, original, resolution, helper)"),
                ("context.WithTimeout(parent, MaxRouteScopedValidationDuration)",
                 "context.WithTimeout(context.Background(), MaxRouteScopedValidationDuration)"),
                ("if parent == nil || parent.Err() != nil", "if parent == nil"),
                ("defer cancelValidation()", "cancelValidation()"),
                ("validation: validation,", "validation: context.Background(),"),
            ),
        }
        for relative, mutations in cases.items():
            source = (REPOSITORY / relative).read_text(encoding="utf-8")
            detail = "published only at the two terminal paths" if relative.endswith("/tunnel.go") else "synchronous preallocation selector"
            for before, after in mutations:
                with self.subTest(path=relative, mutation=before), self.fixture() as root:
                    self.assertEqual(1, source.count(before), before)
                    mutated = source.replace(before, after, 1)
                    self.assertNotEqual(source, mutated)
                    self.write(root, relative, mutated)
                    self.assertTrue(any(detail in item.detail for item in check(root)))

    def test_context_delegation_cannot_add_a_second_native_or_metadata_owner(self) -> None:
        for symbol, relative in (
            ("applyRouteResolutionSelectionWithNativeRulesContext", "third_party/mihomo/tunnel/route_resolution.go"),
            ("resolveMetadataContext", "third_party/mihomo/tunnel/tunnel.go"),
            ("resolveMetadataWithObservedTargetContext", "third_party/mihomo/tunnel/tunnel.go"),
        ):
            for extra in (relative, "third_party/mihomo/tunnel/second_context.go"):
                with self.subTest(symbol=symbol, extra=extra), self.fixture() as root:
                    self.write(root, relative, (REPOSITORY / relative).read_text(encoding="utf-8"))
                    path = root / extra
                    source = path.read_text(encoding="utf-8") if path.exists() else "package tunnel\n"
                    mutated = source + f"\nfunc {symbol}() {{}}\n"
                    self.assertNotEqual(source, mutated)
                    self.write(root, extra, mutated)
                    detail = "exactly one typed" if symbol.startswith("apply") else "published only at the two terminal paths"
                    self.assertTrue(any(detail in item.detail for item in check(root)))

    def test_second_metadata_owner_or_publication_caller_is_rejected(self) -> None:
        definitions = (
            "func resolveMetadata() {}",
            "func wrongCaller() { publishRouteResolution(metadata, proxy.Name(), rule, currentMode, metadata.SpecialProxy) }",
        )
        for definition in definitions:
            with self.subTest(definition=definition), self.fixture() as root:
                self.write(root, "third_party/mihomo/tunnel/second_resolution.go", "package tunnel\n" + definition + "\n")
                self.assertTrue(any(
                    "published only at the two terminal paths" in item.detail for item in check(root)
                ))

    def test_observed_owner_retains_exact_wrapper_match_and_private_terminal_capture(self) -> None:
        relative = "third_party/mihomo/tunnel/tunnel.go"
        source = (REPOSITORY / relative).read_text(encoding="utf-8")
        self.assertIn("proxy, rule, _, err = resolveMetadataWithObservedTarget(metadata)", source)
        focused = lambda root: [item for item in check(root) if item.path.relative_to(root).as_posix() == relative]
        with self.fixture() as root:
            self.write(root, relative, source)
            self.assertEqual([], focused(root))
        for name, mutated in {
            "synthetic wrapper metadata": source.replace("resolveMetadataWithObservedTarget(metadata)", "resolveMetadataWithObservedTarget(syntheticMetadata)", 1),
            "dial in wrapper": source.replace("proxy, rule, _, err = resolveMetadataWithObservedTarget(metadata)", "DialContext(metadata)\nproxy, rule, _, err = resolveMetadataWithObservedTarget(metadata)", 1),
            "discard private capture": source.replace("observed = observeActualTargetMatch", "observeActualTargetMatch", 1),
            "duplicate observed owner": source + "\nfunc resolveMetadataWithObservedTarget() {}\n",
        }.items():
            self.assertNotEqual(source, mutated, name)
            with self.subTest(mutation=name), self.fixture() as root:
                self.write(root, relative, mutated)
                self.assertTrue(any("published only at the two terminal paths" in item.detail for item in focused(root)))

    def test_data_plane_resolution_cannot_claim_constraint_source_or_candidates(self) -> None:
        with self.fixture() as root:
            owner = root / "internal/routing/rule_constraint.go"
            owner.write_text(
                owner.read_text(encoding="utf-8").replace(
                    "type RuleResolutionEvidence struct { Kind string }",
                    "type RuleResolutionEvidence struct { Kind string; Source string; CandidatePaths []string }",
                ),
                encoding="utf-8",
            )
            violations = check(root)
            self.assertTrue(any("constraint source and candidate metadata remain Core-owned" in item.detail for item in violations))

    def test_second_snapshot_builder_or_missing_capacity_is_rejected(self) -> None:
        with self.fixture() as root:
            self.write(
                root,
                "internal/routing/second_snapshot.go",
                "package routing\nfunc BuildRoutePlanSnapshot() {}\n",
            )
            violations = check(root)
            self.assertTrue(any("exactly one production BuildRoutePlanSnapshot owner" in item.detail for item in violations))

            second = root / "internal/routing/second_snapshot.go"
            second.unlink()
            snapshot = root / "internal/routing/route_plan_snapshot.go"
            snapshot.write_text(
                snapshot.read_text(encoding="utf-8").replace(
                    "MaxRoutePlanSnapshotPlans             = 4_096",
                    "MaxRoutePlanSnapshotPlans             = 40_960",
                ),
                encoding="utf-8",
            )
            violations = check(root)
            self.assertTrue(any("omitted bounded canonical invariant" in item.detail for item in violations))

    def test_second_core_snapshot_composition_owner_is_rejected(self) -> None:
        with self.fixture() as root:
            self.write(
                root,
                "internal/appservice/second_snapshot.go",
                "package appservice\nfunc BuildRuntimeRoutePlanSnapshot() {}\n",
            )
            violations = check(root)
            self.assertTrue(any("exactly one Core RoutePlanSnapshot composition owner" in item.detail for item in violations))

    def test_automatic_probe_cannot_restore_business_host_http_delay(self) -> None:
        with self.fixture() as root:
            monitor = root / (
                "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
                "RuntimeConnectionMonitor.kt"
            )
            monitor.write_text(
                monitor.read_text(encoding="utf-8") +
                '\nval legacy = MihomoDelayProbeRequest(targetURL = "https://business.example/")\n',
                encoding="utf-8",
            )
            violations = check(root)
            self.assertTrue(any("must not restore business-host HTTP probing" in item.detail for item in violations))

    def test_snapshot_install_cannot_reload_or_lose_atomic_owner(self) -> None:
        with self.fixture() as root:
            owner = root / "mobile/mihomo/route_plan_snapshot.go"
            owner.write_text(
                owner.read_text(encoding="utf-8") + "\nfunc bad() { ReloadConfig() }\n",
                encoding="utf-8",
            )
            violations = check(root)
            self.assertTrue(any("must not execute a second route pipeline" in item.detail for item in violations))

    def test_snapshot_selector_cannot_rank_on_the_data_plane(self) -> None:
        with self.fixture() as root:
            owner = root / "mobile/mihomo/route_plan_snapshot.go"
            owner.write_text(
                owner.read_text(encoding="utf-8") + "\nfunc badSelector() { routing.Rank() }\n",
                encoding="utf-8",
            )
            violations = check(root)
            self.assertTrue(any("must not execute a second route pipeline" in item.detail for item in violations))

    def test_retired_decision_cache_execution_path_cannot_return(self) -> None:
        with self.fixture() as root:
            compiler = root / "internal/compiler/mihomo/compiler.go"
            compiler.write_text('add("decision_cache", value)', encoding="utf-8")
            violations = check(root)
            self.assertTrue(any("retired dynamic DecisionCache execution path was restored" in item.detail for item in violations))

    def test_op123_cannot_reintroduce_host_projected_policy(self) -> None:
        with self.fixture() as root:
            host = root / (
                "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/"
                "AndroidHostInternalRuntimeCore.kt"
            )
            host.write_text(
                host.read_text(encoding="utf-8") +
                "\nfun legacy() = setSnapshot(it.toPlanningSnapshot())\n",
                encoding="utf-8",
            )
            violations = check(root)
            self.assertTrue(any("must not reintroduce Host-projected policy" in item.detail for item in violations))

    def test_ar7_flutter_cannot_invent_policy_or_cache_route_authority(self) -> None:
        with self.fixture() as root:
            self.write(
                root,
                "ui/flutter/lib/home/adaptive_routing_status_card.dart",
                "PolicyWeights duplicated; switch (policy.strategy) {}\n",
            )
            self.write(
                root,
                "ui/flutter/lib/diagnostics/rule_explanation.dart",
                "layer: RuleExplanationLayer.decisionCache\n",
            )
            violations = check(root)
            self.assertTrue(any("not duplicate policy parameters" in item.detail for item in violations))
            self.assertTrue(any("path-learning records as executable" in item.detail for item in violations))

    def test_product_surfaces_cannot_restore_cache_rules_or_reload_copy(self) -> None:
        with self.fixture() as root:
            self.write(
                root,
                "ui/flutter/lib/diagnostics/effective_rule_stack.dart",
                "key: EffectiveLayerKey.decisionCache\nconfig.decisionCache.length\n",
            )
            violations = check(root)
            self.assertTrue(any("executable rule stack" in item.detail for item in violations))

    def test_ordinary_home_cannot_guess_a_route_from_candidates(self) -> None:
        with self.fixture() as root:
            self.write(
                root,
                "ui/flutter/lib/home/simple_home_page.dart",
                "final route = config.availablePaths.first;\n",
            )
            violations = check(root)
            self.assertTrue(any("must not guess a route" in item.detail for item in violations))

    def test_ar7_typed_policy_route_and_migration_models_are_required(self) -> None:
        with self.fixture() as root:
            self.write(root, "contracts/netpilot/v1/read_models.proto", "message LegacyOnly {}\n")
            violations = check(root)
            self.assertTrue(any("AR7 typed UI read model" in item.detail for item in violations))

    def test_ar7_migration_must_reuse_fenced_builtin_selection(self) -> None:
        with self.fixture() as root:
            self.write(
                root,
                "ui/flutter/lib/home/home_controller_runtime_actions.dart",
                "migrateAdaptiveRoutingPolicy() { preview.behaviorEquivalent; }\n",
            )
            violations = check(root)
            self.assertTrue(any("fenced atomic selection" in item.detail for item in violations))

    def test_ar7_new_profiles_cannot_recreate_v1_migration_debt(self) -> None:
        with self.fixture() as root:
            self.write(
                root,
                "ui/flutter/lib/bridge/control_v1_client.dart",
                "const ref = BuiltInPolicyRef(id: 'smart-balanced-v1', version: 1);\n",
            )
            violations = check(root)
            self.assertTrue(any("must select the current v2 model" in item.detail for item in violations))

    def fixture(self):
        temporary = tempfile.TemporaryDirectory()
        root = Path(temporary.name)
        self.addCleanup(temporary.cleanup)

        self.write(
            root,
            "internal/appservice/runtime_plan.go",
            "package appservice\nfunc PlanRuntimePath(req any) any { return routing.Rank(input) }\n",
        )
        self.write(
            root,
            "internal/appservice/runtime_route_plan_snapshot.go",
            "package appservice\n"
            "func BuildRuntimeRoutePlanSnapshot() {\n"
            "routing.RouteEnforcementEnforce\n"
            "routing.ResolveRuleConstraint()\n"
            "routing.Rank()\n"
            "routing.BuildRoutePlanSnapshot()\n"
            "}\n",
        )
        self.write(
            root,
            "internal/controlv1/runtime_host_operations.go",
            "package controlv1\n"
            "var state = e.Service.RuntimeConfig(ctx, request)\n"
            "var retired = request.GetSnapshot() != nil\n"
            "var plan = appservice.PlanRuntimePath(request)\n",
        )
        self.write(
            root,
            "contracts/netpilot/v1/common.proto",
            "enum Operation { OPERATION_PLAN_RUNTIME_PATHS = 123; OPERATION_BUILD_ROUTE_PLAN_SNAPSHOT = 133; }\n",
        )
        self.write(
            root,
            "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/RuntimeConnectionMonitor.kt",
            "class RuntimeConnectionMonitor(\n"
            "  private val runtimePathPlanner: AndroidRuntimePathPlanningPort,\n"
            "  private val probe = MihomoConnectProbeClient()::probe,\n"
            ") { fun run() {\n"
            "runtimePathPlanner.plan(snapshot, host)\n"
            "routePlan.primary\nroutePlan.secondary\n"
            "probeEnvironment(context)\nprobeGate.tryStartProbe(key, environment)\n"
            "scheduleRoutePlanSnapshotInstall()\n"
            "core.build(snapshot, artifact)\n"
            "installer.installForOwner(built.canonicalPayload, built.expectation, ownerEpoch)\n"
            "!built.sourceStateVersion.covers(snapshot.stateVersion)\nfresh.stateVersion != built.sourceStateVersion\nbuilt.configurationRevision != snapshot.configurationRevision\n"
            "built.planningNetworkContext != plannedNetwork\n"
            "} }\n",
        )
        self.write(
            root,
            "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/AndroidHostInternalRuntimeCore.kt",
            "class Core {\n"
            "  fun plan(snapshot: AndroidRuntimeSnapshot) = setContext(it.toPlanningContext(value))\n"
            "  fun snapshot() { Operation.OPERATION_BUILD_ROUTE_PLAN_SNAPSHOT; setBuildRoutePlanSnapshot(request); validateRoutePlanSnapshotResponse(); AndroidRoutePlanSnapshotExpectation() }\n"
            "  private fun AndroidRuntimeSnapshot.toPlanningContext(value: Any): RuntimePathPlanningContext = TODO()\n"
            "}\n"
            "data class Decision(val routePlan: RuntimeRoutePlanEvidence?)\n",
        )
        self.write(
            root,
            "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/RuntimePathSelector.kt",
            "data class Decision(val routePlan: RuntimeRoutePlanEvidence?)\n",
        )
        debt_sources = {
            "internal/appservice/decision_engine.go":
                "package appservice\nfunc selectPath() { return rankLegacyDecisionPath(input) }\n",
            "internal/appservice/legacy_rank_adapter.go":
                "package appservice\nfunc rankLegacyDecisionPath() { routing.Rank(input) }\n",
            "internal/compiler/mihomo/compiler.go": "package mihomo\n",
            "internal/appservice/runtime_reporting.go": "package appservice\n",
            "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/AndroidMainActivityComposition.kt":
                "coreRuntimeCommitStager.stage(commit)",
        }
        for path, source in debt_sources.items():
            self.write(root, path, source)

        routing_sources = {
            "internal/routing/types.go": (
                "package routing\n"
                "type CanonicalPolicySpec struct { AdaptiveScope string; EnforcementMode string; AllowedPaths []string }\n"
                "type PathGraph struct { Roots []string }\n"
            ),
            "internal/routing/rank_types.go":
                "package routing\ntype RoutePlan struct { Paths []string }\n",
            "internal/routing/rank_prepare.go":
                "package routing\nfunc PrepareRankContext() {}\n",
            "internal/routing/rank.go":
                "package routing\nfunc Rank() {}\n",
            "internal/routing/path_graph.go":
                "package routing\nfunc BuildPathGraph() {}\n",
            "internal/routing/policy_compile.go": (
                "package routing\n"
                "func CompileCanonicalPolicy() {}\n"
                "func normalizeLegacyStrategy() {}\n"
            ),
            "internal/routing/canonical.go":
                "package routing\nfunc ValidateCanonicalPolicySpec() {}\n",
            "internal/routing/rule_constraint.go": (
                "package routing\n"
                "type RuleConstraint struct { Class string }\n"
                "type RuleResolutionEvidence struct { Kind string }\n"
                "func ResolveRuleConstraint() {}\n"
                "func BuildCandidateScope() {}\n"
            ),
            "internal/routing/route_plan_snapshot.go": (
                "package routing\n"
                "const MaxRoutePlanSnapshotPlans             = 4_096\n"
                "const MaxRoutePlanSnapshotBytes             = 1024 * 1024\n"
                "type RoutePlanSnapshot struct { PlanIdentitySHA256 string; DroppedPlanCount int }\n"
                "func BuildRoutePlanSnapshot() { BuildCandidateScope() }\n"
                "func ValidateRoutePlanSnapshot() {}\n"
                "func CanonicalRoutePlanSnapshotBytes() { routePlanSnapshotContentSHA256() }\n"
                "func ParseCanonicalRoutePlanSnapshot() {}\n"
            ),
        }
        for path, source in routing_sources.items():
            self.write(root, path, source)

        self.write(
            root,
            "third_party/mihomo/tunnel/route_resolution.go",
            "package tunnel\n"
            "type RouteResolution struct { Kind string }\n"
            "func SetRouteResolutionObserver() {}\n"
            "func publishRouteResolution() {}\n"
            "func SetRouteResolutionSelector() {}\n"
            "func (r RouteResolution) MatchNativeRule(rule C.Rule) {\n"
            "if !ctx.active.Load() || !ruleauthority.IsCurrent(r.AuthoritySource) { return }\n"
            "if !ctx.inMatch.CompareAndSwap(false, true) { return }\n"
            "defer ctx.inMatch.Store(false)\n"
            "matched, adapter = rule.Match(ctx.metadata, ctx.helper)\n"
            "}\n"
            "func applyRouteResolutionSelectionWithNativeRules(metadata *C.Metadata, original C.Proxy, resolution RouteResolution, helper C.RuleMatchHelper) C.Proxy {\n"
            "ctx := &routeNativeRuleContext{resolution: resolution, metadata: metadata, original: original, helper: helper,}\n"
            "ctx.active.Store(true)\n"
            "resolution.nativeRuleContext = ctx\n"
            "defer ctx.active.Store(false)\n"
            "return applyRouteResolutionSelection(metadata, original, resolution)\n"
            "}\n"
            "func applyRouteResolutionSelection() {\n"
            "SecondaryAdapter\nFallbackAdapters\n"
            "metadata.NetWork != C.TCP\n"
            "metadata.RoutePlanSecondaryAdapter = selection.SecondaryAdapter\n"
            "}\n",
        )
        self.write(
            root,
            "third_party/mihomo/tunnel/tunnel.go",
            "package tunnel\n"
            "func resolveMetadata(metadata *C.Metadata) (proxy C.Proxy, rule C.Rule, err error) {\n"
            "if metadata.SpecialProxy != \"\" {\n"
            "proxy = proxies[metadata.SpecialProxy]\n"
            "if err == nil && proxy != nil {\n"
            "bindMatchedRuleAuthority(metadata, matchAuthority)\n"
            "resolution := publishRouteResolution(metadata, proxy.Name(), rule, currentMode, metadata.SpecialProxy)\n"
            "proxy = applyRouteResolutionSelection(metadata, proxy, resolution)\n"
            "}\nreturn\n}\n"
            "helper := C.RuleMatchHelper{}\n"
            "switch currentMode {\n"
            "case Direct: proxy = proxies[\"DIRECT\"]\n"
            "case Global: proxy = proxies[\"GLOBAL\"]\n"
            "default: proxy, rule, err = match(metadata, helper)\n"
            "}\n"
            "if err == nil && proxy != nil {\n"
            "bindMatchedRuleAuthority(metadata, matchAuthority)\n"
            "resolution := publishRouteResolution(metadata, proxy.Name(), rule, currentMode, \"\")\n"
            "observeActualTargetMatch(metadata, proxy, rule, resolution)\n"
            "proxy = applyRouteResolutionSelectionWithNativeRules(metadata, proxy, resolution, helper)\n"
            "}\nreturn\n"
            "}\n"
            "func handleTCPConn() {\n"
            "dialTCPRoutePlan()\n"
            "completeTCPRouteHandshake()\n"
            "RememberClosedInfo\n"
            "}\n",
        )
        self.write(
            root,
            "third_party/mihomo/tunnel/route_dial.go",
            "package tunnel\n"
            "func dialTCPRoutePlan() {\n"
            "results := make(chan tcpRouteDialResult, 2)\n"
            "time.NewTimer(time.Duration(metadata.RoutePlanHedgeDelayMS))\n"
            "startSecondary()\n"
            "routePlanFallbackProxies(metadata, primary, secondary)\n"
            "}\n"
            "func completeTCPRouteHandshake() { remote.Write(peekBytes) }\n",
        )
        self.write(
            root,
            "mobile/mihomo/connect_probe.go",
            "package mihomo\n"
            "const maxConnectProbeCandidates = 2\n"
            "var connectProbeDialSlots = 1\n"
            "func ConnectProbePathsJSON() { context.WithTimeout() }\n",
        )
        self.write(
            root,
            "mobile/mihomo/route_plan_snapshot.go",
            "package mihomo\n"
            "var installed atomic.Pointer[installedRoutePlanSnapshotState]\n"
            "var _ = ErrRoutePlanSnapshotStale\n"
            "var _ = ErrRoutePlanSnapshotConflict\n"
            "var _ = ErrRoutePlanSnapshotOwner\n"
            "var entriesByFingerprint = 1\n"
            "func InstallRoutePlanSnapshotJSON() { routing.ParseCanonicalRoutePlanSnapshot() }\n"
            "func selectInstalledRoutePlan() { entry.Plan.ValidUntilUnixMS <= time.Now().UnixMilli(); entry.Constraint.EnforcementMode == routing.RouteEnforcementEnforce }\n",
        )
        self.write(
            root,
            "mobile/mihomo/mihomo.go",
            "package mihomo\n"
            "func lifecycle() {\n"
            "clearInstalledRoutePlanSnapshot()\n"
            "tunnel.SetRouteResolutionSelector(selectInstalledRoutePlan)\n"
            "tunnel.ClearRouteResolutionSelector()\n"
            "clearInstalledRoutePlanSnapshot()\n"
            "clearInstalledRoutePlanSnapshot()\n"
            "clearInstalledRoutePlanSnapshot()\n"
            "}\n",
        )
        self.write(
            root,
            "ui/flutter/android/app/src/main/kotlin/app/netpilot/android/NetpilotVpnService.kt",
            "class Service {\n"
            "val environment = AndroidRuntimeProbeEnvironmentProvider\n"
            "val core = routePlanSnapshotCore = AndroidProductionRuntimeCorePorts\n"
            "val installer = routePlanSnapshotInstaller = AndroidMihomoRoutePlanSnapshotInstaller()\n"
            "}\n",
        )

        for relative in (
            "third_party/mihomo/tunnel/route_scoped_tls_hello.go",
            "third_party/mihomo/tunnel/route_scoped_background.go",
            "third_party/mihomo/tunnel/route_scoped_tls_race.go",
            "third_party/mihomo/tunnel/route_scoped_tls_comparison.go",
            "third_party/mihomo/adapter/outbound/hysteria2_response.go",
            "third_party/mihomo/adapter/outbound/hysteria2.go",
            "third_party/mihomo/tunnel/route_scoped_plain_race.go",
            "third_party/mihomo/tunnel/route_scoped_tcp_sequence.go",
            "internal/appservice/enhancement_target_selection.go",
            "internal/appservice/enhancement_runtime_binding.go",
        ):
            self.write(root, relative, (REPOSITORY / relative).read_text(encoding="utf-8"))

        class FixtureContext:
            def __enter__(self_nonlocal):
                return root

            def __exit__(self_nonlocal, exc_type, exc, traceback):
                temporary.cleanup()
                return False

        return FixtureContext()

    @staticmethod
    def write(root: Path, relative: str, content: str) -> None:
        path = root / relative
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(content, encoding="utf-8")


if __name__ == "__main__":
    unittest.main()
