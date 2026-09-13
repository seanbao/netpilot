"""Exact additive descriptor and immutable historical-body controls, not UAT."""
import importlib.util
import json
from pathlib import Path
import re
import unittest

ROOT = Path(__file__).resolve().parents[2]
SPEC = importlib.util.spec_from_file_location("draft_catalog_protocol", ROOT / "scripts/targetlab/verify_scoped_authority_fair20_report.py")
V = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(V)
OLD = "acec89af195f7f17931dee75da2645327cf5c8bbfa3f9583695f4e47b3ae5479"
PRE_ADDRESS = "5adc43c712acef43c49f40aafd9265576b6b3fb1da39098a4113f4b8b1fb20fa"
PRE_INTRODUCTION = "66d60a49380790429f1a97773bb7b7f11b46b404e1d09081153b5ece70b0b6e8"
PRE_SUBSCRIPTION_CHECK = "ed03751571368d80505cc4d7de042a679408515cb9d14691b6b6307849c50504"
PRE_TRUSTED_LAN = "75b9ca5963a314ad12416f48c52862297124a6f98df285278aa9a0efee5de07b"
CURRENT = "367742cc6640028633a7d85a35ac7dd7fb30e9a1f92b6e2748980a626fe2bc08"
PRE_TLS_RACE = "a7decc40f0ccd27d018af4b837034524b61397c15d62a09b79333808bff90951"
PRE_LIVE_SELECTORS = "25f703ec7d12009bf28b946a23c35bce56748ea50e344eb0f38652e79ad898aa"
PRE_SELECTOR_OVERRIDES = "fa1717cbcc90764e303c58f01b7c88b5fe30f42d2621880c4f7fcfe07773edee"
PRE_ROUTE_SOURCE = "574df6b9d6d3521db0ef9270567c3b8bb17ce296e8d84d9078f025d1fbe0b1f0"
# Pins copied from both existing adapters before this descriptor extension.
BINDINGS = {'ordinary_datagram_six_current': ('5828398c849a710f15fa1a09e47e405e42afef87e457b717d78952e0d72fb266', (142, 143)), 'persistent_repair_core_current': ('561bbab9c8fb104c4de347f708d3d75111fa0738ab4089786bb0b78011631c9f', (120, 150, 151, 152, 153)), 'persistent_repair_toggle_core_current': ('5aebc208a95e6eacd470c881a930ff545341be64353588129e25cfe14e8321bc', (120, 150, 151, 152, 153, 154)), 'profile_repair_input_core_current': ('1fd7b451756c74c5ec8ab9d3e763c57e08c416f2c4f2d20b811cfbe79cafc21c', (120, 134, 135, 136, 137, 155, 156)), 'runtime_transfer_core_current': ('666b732ab09982f1dd5c1ff0ba0c5f809760a4d77da6c2c2001e2914840dd0b4', (118,)), 'scoped_automatic_transfer_core_current': ('0db10c6e60327908018a591891706acbfca67eac9c1d7ad8e477f26528284f52', (162,)), 'scoped_persistent_core_current': ('6aaab6a232590d4c84dc7d273c29ff6477b615a9eb2a6f967ef1e24f4c423b5d', (150, 151, 152, 153)), 'scoped_profile_repair_inputs_core_current': ('bc99233ce3f79d82ce01f9f0b28619e0c157bb5dbe99fa0fb239ab5c1793938a', (120, 134, 135, 136, 137, 155, 156)), 'scoped_target_transfer_core_current': ('b5232fa2003d6dbfd7c5157c60f53c197df9a2d7130a8457853ffb5de93d6fdc', (162,)), 'scoped_temporary_native_core_current': ('bc27b1bd55eca6bb3923320673108d437aa65837e6e94ce104d1f31e153f547b', (146, 147, 148, 149, 158, 159)), 'scoped_temporary_target_core_current': ('520a0713ab419df4cab30400018a7e1a826db725669d41153890e174c1fe498b', (120, 146, 147, 148, 149, 158, 159)), 'scoped_transfer_direction_stop_current': ('3aba1101762e895a42a972a4f1f4dd4f291ef7e88b3bd7df663d441a70574894', (162,)), 'scoped_transfer_page_final_current': ('e556ef85f2879e05d9ab8ac8d0add765e9b731e648d493dec4e48d7e79fe93a2', (142, 162, 163)), 'scoped_transfer_repeated_review_current': ('cb5249ef168cff06db335e4d6396b2cbe15f9f84add6b872bd31b3414bd21a53', (158, 159, 162))}

def varint(value):
    result = bytearray()
    while value >= 128:
        result.append((value & 127) | 128)
        value >>= 7
    result.append(value)
    return bytes(result)

def field(number, kind, value):
    prefix = varint((number << 3) | kind)
    return prefix + (varint(value) if kind == 0 else varint(len(value)) + value if kind == 2 else value)

def camel(snake):
    parts = snake.split("_")
    return parts[0] + "".join(p.title() for p in parts[1:])

class DraftMetadataDescriptorCompatibility(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.current_bytes = (ROOT / "contracts/netpilot/v1/schema.pb").read_bytes()
        snapshots = ROOT / "scripts/targetlab/descriptor_snapshots"
        cls.pre_race_bytes = (snapshots / "pre-tls-race-a7de.schema.pb").read_bytes()
        cls.pre_live_bytes = (snapshots / "pre-live-selectors-25f7.schema.pb").read_bytes()
        cls.pre_selector_bytes = (snapshots / "pre-selector-overrides-fa17.schema.pb").read_bytes()
        cls.pre_route_source_bytes = (snapshots / "pre-route-source-574d.schema.pb").read_bytes()
        cls.pre_lan_bytes = (snapshots / "pre-trusted-lan-subscription-75b9.schema.pb").read_bytes()
        cls.pre_subscription_bytes = (snapshots / "pre-subscription-check-ed03.schema.pb").read_bytes()
        cls.pre_introduction_bytes = (snapshots / "pre-profile-introduction-66d6.schema.pb").read_bytes()
        cls.pre_address_bytes = (snapshots / "pre-address-lookup-5adc.schema.pb").read_bytes()
        cls.old_bytes = (snapshots / "pre-draft-metadata-acec.schema.pb").read_bytes()
        cls.current = V.Protocol(cls.current_bytes)
        cls.pre_selector = V.HistoricalPreSelectorOverridesProtocol(cls.pre_selector_bytes)
        cls.pre_route_source = V.HistoricalPreRouteSourceProtocol(cls.pre_route_source_bytes)
        cls.pre_lan = V.HistoricalPreTrustedLANSubscriptionProtocol(cls.pre_lan_bytes)
        cls.pre_subscription = V.HistoricalPreSubscriptionCheckProtocol(cls.pre_subscription_bytes)
        cls.pre_introduction = V.HistoricalPreProfileIntroductionProtocol(cls.pre_introduction_bytes)
        cls.pre_address = V.HistoricalPreAddressLookupProtocol(cls.pre_address_bytes)
        cls.old = V.HistoricalPreDraftMetadataProtocol(cls.old_bytes)

    def test_only_exact_named_descriptors_and_envelope_versions_are_selected(self):
        self.assertEqual(V.sha(self.current_bytes), CURRENT)
        self.assertEqual(V.sha(self.pre_live_bytes), PRE_LIVE_SELECTORS)
        self.assertEqual(V.sha(self.pre_selector_bytes), PRE_SELECTOR_OVERRIDES)
        self.assertEqual(V.sha(self.pre_route_source_bytes), PRE_ROUTE_SOURCE)
        self.assertEqual(V.sha(self.pre_lan_bytes), PRE_TRUSTED_LAN)
        self.assertEqual(V.sha(self.pre_subscription_bytes), PRE_SUBSCRIPTION_CHECK)
        self.assertEqual(V.sha(self.pre_introduction_bytes), PRE_INTRODUCTION)
        self.assertEqual(V.sha(self.pre_address_bytes), PRE_ADDRESS)
        self.assertEqual(V.sha(self.old_bytes), OLD)
        self.assertEqual(self.current.fingerprint, "sha256:" + CURRENT)
        self.assertEqual(self.pre_lan.fingerprint, "sha256:" + PRE_TRUSTED_LAN)
        self.assertEqual(self.pre_subscription.fingerprint, "sha256:" + PRE_SUBSCRIPTION_CHECK)
        self.assertEqual(self.pre_introduction.fingerprint, "sha256:" + PRE_INTRODUCTION)
        self.assertEqual(self.pre_address.fingerprint, "sha256:" + PRE_ADDRESS)
        self.assertEqual(self.old.fingerprint, "sha256:" + OLD)
        versions = [
            (V.Protocol, self.current_bytes),
            (V.HistoricalPreTLSRaceProtocol, self.pre_race_bytes),
            (V.HistoricalPreLiveSelectorsProtocol, self.pre_live_bytes),
            (V.HistoricalPreSelectorOverridesProtocol, self.pre_selector_bytes),
            (V.HistoricalPreRouteSourceProtocol, self.pre_route_source_bytes),
            (V.HistoricalPreTrustedLANSubscriptionProtocol, self.pre_lan_bytes),
            (V.HistoricalPreSubscriptionCheckProtocol, self.pre_subscription_bytes),
            (V.HistoricalPreProfileIntroductionProtocol, self.pre_introduction_bytes),
            (V.HistoricalPreAddressLookupProtocol, self.pre_address_bytes),
            (V.HistoricalPreDraftMetadataProtocol, self.old_bytes),
        ]
        for reader, own in versions:
            for _, other in versions:
                if own != other:
                    with self.assertRaises(V.Rejected): reader(other)
            with self.assertRaises(V.Rejected): reader(own + b"\x00")

    def test_wave3_scoped_tls_race_is_the_only_descriptor_change(self):
        additions = []
        def strip_file(body):
            result = bytearray()
            for n, k, value in V.wire(body):
                if n == 4:
                    name = V.descriptor_text(V.numbered(value), 1)
                    if name == "RuntimeEnhancementTLSHelloRace":
                        fields = [V.numbered(v) for t, _, v in V.wire(value) if t == 2]
                        self.assertEqual([(V.descriptor_text(f, 1), f[3][0], f[5][0]) for f in fields], [
                            ("primary_candidate_identity", 1, 9), ("secondary_candidate_identity", 2, 9),
                            ("winner_candidate_identity", 3, 9), ("winner_attempt_id", 4, 9),
                            ("client_hello_to_server_hello_us", 5, 4), ("observed_at_unix_ms", 6, 3)])
                        additions.append(name)
                        continue
                    if name == "RuntimeEnhancementTargetCacheEntry":
                        saved = bytearray()
                        for t, kind, v in V.wire(value):
                            if t == 2 and V.numbered(v)[3] == [14]:
                                facts = V.numbered(v)
                                self.assertEqual(V.descriptor_text(facts, 1), "last_tls_hello_race")
                                self.assertEqual(V.descriptor_text(facts, 6), ".netpilot.v1.RuntimeEnhancementTLSHelloRace")
                                self.assertEqual(facts[5], [11])
                                additions.append("last_tls_hello_race")
                            else:
                                saved.extend(field(t, kind, v))
                        value = bytes(saved)
                result.extend(field(n, k, value))
            return bytes(result)
        stripped = b"".join(field(n, k, strip_file(v) if n == 1 else v) for n, k, v in V.wire(self.current_bytes))
        self.assertCountEqual(additions, ["RuntimeEnhancementTLSHelloRace", "last_tls_hello_race"])
        self.assertEqual(V.sha(stripped), PRE_TLS_RACE)
        self.assertEqual(stripped, self.pre_race_bytes)

    def test_removing_only_wave_v3_1_additions_recovers_exact_v2_descriptor(self):
        added_messages = {"LiveSelectorGroupState", "ReadLiveSelectorGroupsRequest", "ReadLiveSelectorGroupsResponse"}
        added_fields = {
            "ExecuteRequest": {167},
            "ExecuteResponse": {167},
            "RuntimeEnhancementDatagramAttempt": {15, 16},
            "RuntimeTargetVerificationBegin": {12},
            "RuntimeTargetVerificationResult": {16, 17},
            "VerifyRuntimeTargetResponse": {23},
        }
        added_presence = {
            "RuntimeTargetVerificationBegin": {"_verification_mode"},
            "RuntimeTargetVerificationResult": {"_negotiated_alpn", "_quic_handshake_ms"},
            "VerifyRuntimeTargetResponse": {"_verification_mode"},
        }

        def strip_file(body):
            output = bytearray()
            for number, kind, value in V.wire(body):
                if number == 4:
                    name = V.descriptor_text(V.numbered(value), 1)
                    if name in added_messages:
                        continue
                    value = b"".join(field(n, k, v) for n, k, v in V.wire(value)
                                     if not (n == 2 and V.numbered(v)[3][0] in added_fields.get(name, set()))
                                     and not (n == 8 and V.descriptor_text(V.numbered(v), 1) in added_presence.get(name, set())))
                if number == 5 and V.descriptor_text(V.numbered(value), 1) == "Operation":
                    value = b"".join(field(n, k, v) for n, k, v in V.wire(value)
                                     if n != 2 or V.numbered(v)[2] != [167])
                output.extend(field(number, kind, value))
            return bytes(output)

        stripped = b"".join(field(n, k, strip_file(v) if n == 1 else v)
                            for n, k, v in V.wire(self.pre_race_bytes))
        self.assertEqual(stripped, self.pre_live_bytes)

    def test_removing_only_wave_v2_1_additions_recovers_exact_predecessor(self):
        fields = {
            "ExecuteRequest": {166},
            "ExecuteResponse": {166},
            "ProfileProxyGroup": {3, 4},
            "RuntimeConfigResponse": {18},
            "ScopedEnhancementExecutionStatus": {16, 17},
            "RuntimeEnhancementDatagramAttempt": {13, 14},
        }
        messages = {
            "SelectGroupMember", "ResetGroupSelection", "ResetAllGroupSelections",
            "SetSelectorGroupSelectionRequest", "SetSelectorGroupSelectionResponse",
            "SelectorGroupSelection", "SelectorGroupOverridesSnapshot",
        }
        seen_fields, seen_messages, seen_oneofs, seen_values = set(), set(), set(), []

        def strip_message(body, name):
            output = bytearray()
            for number, kind, value in V.wire(body):
                if number == 2 and (tag := V.numbered(value)[3][0]) in fields.get(name, set()):
                    seen_fields.add((name, tag))
                    continue
                if number == 8 and name == "ScopedEnhancementExecutionStatus":
                    oneof = V.descriptor_text(V.numbered(value), 1)
                    if oneof in {"_udp_enabled", "_udp_sniff_blocked"}:
                        seen_oneofs.add(oneof)
                        continue
                output.extend(field(number, kind, value))
            return bytes(output)

        def strip_operation(body):
            output = bytearray()
            for number, kind, value in V.wire(body):
                if number == 2 and V.numbered(value)[2] == [166]:
                    seen_values.append(V.descriptor_text(V.numbered(value), 1))
                    continue
                output.extend(field(number, kind, value))
            return bytes(output)

        def strip_file(body):
            output = bytearray()
            for number, kind, value in V.wire(body):
                if number == 4:
                    name = V.descriptor_text(V.numbered(value), 1)
                    if name in messages:
                        seen_messages.add(name)
                        continue
                    value = strip_message(value, name)
                elif number == 5 and V.descriptor_text(V.numbered(value), 1) == "Operation":
                    value = strip_operation(value)
                output.extend(field(number, kind, value))
            return bytes(output)

        stripped = b"".join(field(n, k, strip_file(v) if n == 1 else v) for n, k, v in V.wire(self.pre_live_bytes))
        self.assertEqual(seen_fields, {(name, tag) for name, tags in fields.items() for tag in tags})
        self.assertEqual(seen_messages, messages)
        self.assertEqual(seen_oneofs, {"_udp_enabled", "_udp_sniff_blocked"})
        self.assertEqual(seen_values, ["OPERATION_SET_SELECTOR_GROUP_SELECTION"])
        self.assertEqual(stripped, self.pre_selector_bytes)

    def test_removing_additive_runtime_fields_recovers_exact_descriptors(self):
        def without_node_traffic(body):
            if not V.descriptor_text(V.numbered(body), 1).endswith("/read_models.proto"):
                return body
            out = bytearray()
            for n, k, v in V.wire(body):
                if n == 4:
                    name = V.descriptor_text(V.numbered(v), 1)
                    if name in {"RuntimeNodeTraffic", "RuntimeSessionNodeTraffic"}:
                        continue
                    if name == "RuntimeMonitorStatus":
                        v = b"".join(
                            field(fn, fk, fv) for fn, fk, fv in V.wire(v)
                            if fn != 2 or V.numbered(fv)[3][0] != 22
                        )
                out += field(n, k, v)
            return bytes(out)

        field_info = self.current.messages["netpilot.v1.RuntimeMonitorStatus"][22]
        self.assertEqual(field_info["name"], "session_node_traffic")
        self.assertEqual(field_info["target"], "netpilot.v1.RuntimeSessionNodeTraffic")
        pre_node_traffic = b"".join(
            field(n, k, without_node_traffic(v) if n == 1 else v)
            for n, k, v in V.wire(self.pre_selector_bytes)
        )
        self.assertEqual(V.sha(pre_node_traffic), "ab2959a403cd571262099da40c7eef4d20d105fce987e4bdda8c99824de59515")

        def message(body):
            if V.descriptor_text(V.numbered(body), 1) != "RuntimeObservation":
                return body
            return b"".join(
                field(n, k, v)
                for n, k, v in V.wire(body)
                if n != 2 or V.numbered(v)[3][0] not in {20, 21}
            )

        def file(body):
            if not V.descriptor_text(V.numbered(body), 1).endswith("/read_models.proto"):
                return body
            return b"".join(
                field(n, k, message(v) if n == 4 else v)
                for n, k, v in V.wire(body)
                if (n != 4 or V.descriptor_text(V.numbered(v), 1) != "RuntimeRouteDecision")
                and (n != 5 or V.descriptor_text(V.numbered(v), 1) not in {
                    "RuntimeRouteSource", "RuntimeRouteChangeReason"
                })
            )

        added = self.current.messages["netpilot.v1.RuntimeObservation"][20]
        self.assertEqual(added["name"], "route_source")
        self.assertEqual(added["type"], 14)
        self.assertEqual(added["target"], "netpilot.v1.RuntimeRouteSource")
        self.assertEqual(self.current.enums["netpilot.v1.RuntimeRouteSource"], {
            0: "RUNTIME_ROUTE_SOURCE_UNSPECIFIED",
            1: "RUNTIME_ROUTE_SOURCE_YAML",
            2: "RUNTIME_ROUTE_SOURCE_NETPILOT",
        })
        decision = self.current.messages["netpilot.v1.RuntimeObservation"][21]
        self.assertEqual(decision["name"], "route_decision")
        self.assertEqual(decision["target"], "netpilot.v1.RuntimeRouteDecision")
        self.assertEqual(self.current.enums["netpilot.v1.RuntimeRouteChangeReason"], {
            0: "RUNTIME_ROUTE_CHANGE_REASON_UNSPECIFIED",
            1: "RUNTIME_ROUTE_CHANGE_REASON_FALLBACK",
            2: "RUNTIME_ROUTE_CHANGE_REASON_TRANSFER_COMPARISON",
            3: "RUNTIME_ROUTE_CHANGE_REASON_TRIAL",
        })
        stripped = b"".join(field(n, k, file(v) if n == 1 else v) for n, k, v in V.wire(pre_node_traffic))
        self.assertEqual(stripped, self.pre_route_source_bytes)

    def test_removing_only_trusted_lan_subscription_fields_recovers_exact_8253_descriptor(self):
        additions = {
            ("ProfileSubscriptionMetadata", 7): ("trusted_lan_https", 8),
            ("ProfileUpdateCommand", 10): ("new_subscription_trusted_lan_https", 8),
            ("ProfileUpdateCommand", 11): ("expected_subscription_source_id", 9),
            ("UpdateProfileSubscriptionRequest", 4): ("trusted_lan_https", 8),
            ("FetchProfileSubscriptionRequest", 3): ("trusted_lan_https", 8),
        }
        seen = set()

        def message(body):
            name = V.descriptor_text(V.numbered(body), 1)
            result = bytearray()
            for number, kind, value in V.wire(body):
                if number == 2:
                    item = V.numbered(value)
                    key = name, item[3][0]
                    if key in additions:
                        field_name, field_type = additions[key]
                        self.assertNotIn(key, seen)
                        self.assertEqual(V.descriptor_text(item, 1), field_name)
                        self.assertEqual(item[4], [1])
                        self.assertEqual(item[5], [field_type])
                        self.assertNotIn(9, item)
                        self.assertNotIn(17, item)
                        seen.add(key)
                        continue
                result.extend(field(number, kind, value))
            return bytes(result)

        def file(body):
            if not V.descriptor_text(V.numbered(body), 1).endswith("/read_models.proto"):
                return body
            return b"".join(field(n, k, message(v) if n == 4 else v) for n, k, v in V.wire(body))

        stripped = b"".join(field(n, k, file(v) if n == 1 else v) for n, k, v in V.wire(self.pre_route_source_bytes))
        self.assertEqual(seen, set(additions))
        self.assertEqual(stripped, self.pre_lan_bytes)

    def test_removing_only_subscription_check_additions_recovers_exact_8250_descriptor(self):
        fields = {
            ("ExecuteRequest", 228): ("profile_subscription_check_settings", "ProfileSubscriptionCheckSettingsRequest"),
            ("ExecuteResponse", 228): ("profile_subscription_check_settings", "ProfileSubscriptionCheckSettingsResponse"),
            ("ProfileSubscriptionMetadata", 6): ("source_id", None),
        }
        new_messages = {target for _, target in fields.values() if target is not None}
        seen_fields, seen_messages, seen_values, seen_enums = set(), set(), [], []

        def message(body, name):
            if name in new_messages:
                seen_messages.add(name)
                return None
            output = b""
            for number, kind, value in V.wire(body):
                if number == 2:
                    member = V.numbered(value)
                    key = name, member[3][0]
                    if key in fields:
                        fname, target = fields[key]
                        self.assertEqual(V.descriptor_text(member, 1), fname)
                        self.assertEqual(member[4], [1])
                        self.assertEqual(member[5], [11 if target is not None else 9])
                        self.assertNotIn(17, member)
                        if target is None:
                            self.assertNotIn(9, member)
                        else:
                            self.assertEqual(member[9], [0])
                            self.assertEqual(V.descriptor_text(member, 6), ".netpilot.v1." + target)
                        seen_fields.add(key)
                        continue
                output += field(number, kind, value)
            return output

        def enum(body, name):
            if name == "SubscriptionCheckStatus":
                seen_enums.append(name)
                return None
            output = b""
            for number, kind, value in V.wire(body):
                if name == "Operation" and number == 2:
                    item = V.numbered(value)
                    if item[2] == [228]:
                        seen_values.append(V.descriptor_text(item, 1))
                        continue
                output += field(number, kind, value)
            return output

        def file(body):
            output = b""
            for number, kind, value in V.wire(body):
                if number in (4, 5):
                    name = V.descriptor_text(V.numbered(value), 1)
                    value = (message if number == 4 else enum)(value, name)
                    if value is None:
                        continue
                output += field(number, kind, value)
            return output

        stripped = b"".join(field(n, k, file(v) if n == 1 else v) for n, k, v in V.wire(self.pre_lan_bytes))
        self.assertEqual(seen_fields, set(fields))
        self.assertEqual(seen_messages, new_messages)
        self.assertEqual(seen_values, ["OPERATION_PROFILE_SUBSCRIPTION_CHECK_SETTINGS"])
        self.assertEqual(seen_enums, ["SubscriptionCheckStatus"])
        self.assertEqual(stripped, self.pre_subscription_bytes)

    def test_removing_only_import_guide_preferences_recovers_exact_8239_descriptor(self):
        expected = {"UiPreferences", "UpdateUiPreferencesRequest"}
        removed_fields, removed_oneofs = set(), set()

        def message(body):
            descriptor = V.numbered(body)
            name = V.descriptor_text(descriptor, 1)
            if name not in expected:
                return body
            output = b""
            for number, kind, value in V.wire(body):
                if number == 2:
                    item = V.numbered(value)
                    if item[3] == [6]:
                        self.assertNotIn(name, removed_fields)
                        self.assertEqual(V.descriptor_text(item, 1), "profile_introduction_sha256")
                        self.assertEqual(item[4], [1])
                        self.assertEqual(item[5], [9])
                        self.assertEqual(item[9], [len(descriptor[8]) - 1])
                        self.assertEqual(item[17], [1])
                        removed_fields.add(name)
                        continue
                if number == 8 and V.descriptor_text(V.numbered(value), 1) == "_profile_introduction_sha256":
                    self.assertNotIn(name, removed_oneofs)
                    removed_oneofs.add(name)
                    continue
                output += field(number, kind, value)
            return output

        def file(body):
            name = V.descriptor_text(V.numbered(body), 1)
            if not name.endswith("/read_models.proto"):
                return body
            return b"".join(field(n, k, message(v) if n == 4 else v) for n, k, v in V.wire(body))

        stripped = b"".join(field(n, k, file(v) if n == 1 else v) for n, k, v in V.wire(self.pre_subscription_bytes))
        self.assertEqual(removed_fields, expected)
        self.assertEqual(removed_oneofs, expected)
        self.assertEqual(stripped, self.pre_introduction_bytes)
        self.assertEqual(self.pre_subscription.enums, self.pre_introduction.enums)
        self.assertEqual(set(self.pre_subscription.messages), set(self.pre_introduction.messages))

    def test_removing_only_address_lookup_additions_recovers_every_8232_descriptor_byte(self):
        address_type = "netpilot.v1.RuntimeTargetAddressFilter"
        additions = {
            ("netpilot.v1.RuntimeTargetEvidenceFirstPage", 6): "address",
            ("netpilot.v1.ReadRuntimeTargetEvidenceResponse", 19): "selected_address",
            ("netpilot.v1.RuntimeEnhancementTargetCachePageFirst", 5): "address",
            ("netpilot.v1.ReadRuntimeEnhancementTargetCacheResponse", 18): "selected_address",
        }
        removed = set()
        messages = []

        def message(body, prefix):
            name = prefix + V.descriptor_text(V.numbered(body), 1)
            if name == address_type:
                messages.append(name)
                members = [V.numbered(v) for v in V.numbered(body)[2]]
                self.assertEqual([(V.descriptor_text(f, 1), f[3][0], f[5][0], f[4][0]) for f in members],
                                 [("kind", 1, 9, 1), ("value", 2, 9, 1), ("port", 3, 13, 1)])
                self.assertTrue(all(9 not in f and 17 not in f for f in members))
                return None
            output = b""
            for number, kind, value in V.wire(body):
                if number == 2:
                    f = V.numbered(value)
                    identity = name, f[3][0]
                    if identity in additions:
                        self.assertNotIn(identity, removed)
                        self.assertEqual(V.descriptor_text(f, 1), additions[identity])
                        self.assertEqual(f[4], [1])
                        self.assertEqual(f[5], [11])
                        self.assertEqual(V.descriptor_text(f, 6), "." + address_type)
                        self.assertNotIn(9, f)
                        self.assertNotIn(17, f)
                        removed.add(identity)
                        continue
                output += field(number, kind, value)
            return output

        def file(body):
            prefix = V.descriptor_text(V.numbered(body), 2) + "."
            output = b""
            for number, kind, value in V.wire(body):
                if number == 4:
                    value = message(value, prefix)
                    if value is None:
                        continue
                output += field(number, kind, value)
            return output

        stripped = b"".join(field(n, k, file(v) if n == 1 else v) for n, k, v in V.wire(self.pre_introduction_bytes))
        self.assertEqual(removed, set(additions))
        self.assertEqual(messages, [address_type])
        self.assertEqual(stripped, self.pre_address_bytes)
        self.assertEqual(self.pre_introduction.enums, self.pre_address.enums)
        self.assertEqual(set(self.pre_introduction.messages) - {address_type}, set(self.pre_address.messages))

    def test_removing_only_catalog_additions_recovers_every_original_descriptor_byte(self):
        removed, messages, oneofs = set(), [], []
        expected = {
            ("netpilot.v1.ReadRuleDraftRequest", 3): ("all_profiles_metadata", 8, 1),
            ("netpilot.v1.ReadRuleDraftResponse", 2): ("metadata", 11, 3),
        }
        def message(body, prefix):
            name = prefix + V.descriptor_text(V.numbered(body), 1)
            if name == "netpilot.v1.RuleDraftMetadata":
                messages.append(name)
                items = [V.numbered(v) for v in V.numbered(body)[2]]
                self.assertEqual([(V.descriptor_text(v, 1), v[3][0], v[5][0], v[4][0]) for v in items],
                    [("profile_id", 1, 9, 1), ("rule_id", 2, 9, 1), ("write_id", 3, 9, 1),
                     ("updated_unix_ms", 4, 3, 1), ("content_size_bytes", 5, 13, 1), ("content_sha256", 6, 9, 1)])
                return None
            output = b""
            for number, kind, value in V.wire(body):
                if number == 2:
                    values = V.numbered(value)
                    identity = name, values[3][0]
                    if identity in expected:
                        self.assertNotIn(identity, removed)
                        fname, ftype, label = expected[identity]
                        self.assertEqual(V.descriptor_text(values, 1), fname)
                        self.assertEqual(values[5], [ftype]); self.assertEqual(values[4], [label])
                        if fname == "all_profiles_metadata":
                            self.assertEqual(values[9], [1]); self.assertEqual(values[17], [1])
                        else:
                            self.assertEqual(V.descriptor_text(values, 6), ".netpilot.v1.RuleDraftMetadata")
                            self.assertNotIn(9, values); self.assertNotIn(17, values)
                        removed.add(identity)
                        continue
                if number == 8 and name == "netpilot.v1.ReadRuleDraftRequest" and V.descriptor_text(V.numbered(value), 1) == "_all_profiles_metadata":
                    oneofs.append(name)
                    continue
                if number == 3:
                    value = message(value, name + ".")
                    if value is None: continue
                output += field(number, kind, value)
            return output
        def file(body):
            prefix = V.descriptor_text(V.numbered(body), 2) + "."
            output = b""
            for number, kind, value in V.wire(body):
                if number == 4:
                    value = message(value, prefix)
                    if value is None: continue
                output += field(number, kind, value)
            return output
        stripped = b"".join(field(n, k, file(v) if n == 1 else v) for n, k, v in V.wire(self.pre_address_bytes))
        self.assertEqual(removed, set(expected))
        self.assertEqual(messages, ["netpilot.v1.RuleDraftMetadata"])
        self.assertEqual(oneofs, ["netpilot.v1.ReadRuleDraftRequest"])
        self.assertEqual(stripped, self.old_bytes)
        self.assertEqual(self.pre_address.enums, self.old.enums)
        self.assertEqual(set(self.pre_address.messages) - set(messages), set(self.old.messages))

    def test_adapters_pin_same_families_and_exclude_draft_and_preference_messages(self):
        kotlin = (ROOT / "ui/flutter/android/app/src/test/kotlin/app/netpilot/android/CapturedFixtureReplay.kt").read_text()
        dart = (ROOT / "ui/flutter/test/support/captured_fixture_replay.dart").read_text()
        kotlin_map = {n:(h,tuple(int(v) for v in ns.split(", "))) for n,h,ns in
            re.findall(r'"([^"\n]+)" to Binding\("([0-9a-f]{64})", setOf\(([^)]+)\)\)', kotlin)}
        self.assertEqual(kotlin_map, BINDINGS)
        dart_map = {n:(h,set(re.findall(r"'([^']+)'", ops))) for n,h,ops in
            re.findall(r"'([^'\n]+)': \(\s*'([0-9a-f]{64})',\s*\{(.*?)\}\s*\)", dart, re.S)}
        request_fields = self.pre_address.messages["netpilot.v1.ExecuteRequest"]
        self.assertEqual(dart_map, {n:(h,{camel(request_fields[tag]["name"]) for tag in tags}) for n,(h,tags) in BINDINGS.items()})
        self.assertIn("sha256:" + CURRENT, kotlin); self.assertIn("sha256:" + CURRENT, dart)
        roots, seen_messages, seen_enums = set(), set(), set()
        for _, tags in BINDINGS.values():
            self.assertNotIn(166, tags)
            self.assertNotIn(167, tags)
            self.assertNotIn(221, tags)
            self.assertNotIn(228, tags)
            self.assertNotIn(203, tags)
            self.assertNotIn(204, tags)
            for tag in tags:
                for message in ("ExecuteRequest", "ExecuteResponse"):
                    roots.add(self.pre_address.messages["netpilot.v1." + message][tag]["target"])
        def visit(name):
            if name in seen_messages: return
            seen_messages.add(name)
            self.assertEqual(self.pre_address.messages[name], self.old.messages[name], name)
            for item in self.pre_address.messages[name].values():
                if item["type"] == 11: visit(item["target"])
                if item["type"] == 14:
                    seen_enums.add(item["target"])
                    self.assertEqual(self.pre_address.enums[item["target"]], self.old.enums[item["target"]])
        for name in roots: visit(name)
        self.assertNotIn("netpilot.v1.ReadRuleDraftRequest", seen_messages)
        self.assertNotIn("netpilot.v1.ReadRuleDraftResponse", seen_messages)
        self.assertNotIn("netpilot.v1.RuleDraftMetadata", seen_messages)
        self.assertNotIn("netpilot.v1.UiPreferences", seen_messages)
        self.assertNotIn("netpilot.v1.UpdateUiPreferencesRequest", seen_messages)
        self.assertGreater(len(seen_messages), 100)

    def test_all_original_family_members_decode_identically_without_raw_or_header_changes(self):
        count = 0
        for family, (provenance_sha, operations) in BINDINGS.items():
            directory = ROOT / "ui/flutter/android/app/src/test/resources" / family
            raw = (directory / "provenance.json").read_bytes()
            self.assertEqual(V.sha(raw), provenance_sha)
            provenance = json.loads(raw)
            pins = {item["name"]:item for item in provenance["files"]}
            self.assertEqual(len(pins), len(provenance["files"]))
            requests = sorted(name for name in pins if name.endswith(".request.pb"))
            for name in requests:
                pair = []
                for side, message in (("request", "RequestEnvelope"), ("response", "ResponseEnvelope")):
                    filename = name[:-len("request.pb")] + side + ".pb"
                    data = (directory / filename).read_bytes(); pin = pins[filename]
                    self.assertEqual(V.sha(data), pin["sha256"]); self.assertEqual(len(data), pin["bytes"])
                    before = self.old.decode(message, data)
                    previous = self.pre_address.decode(message, data)
                    before_introduction = self.pre_introduction.decode(message, data)
                    before_subscription = self.pre_subscription.decode(message, data)
                    before_lan = self.pre_lan.decode(message, data)
                    before_selector = self.pre_selector.decode(message, data)
                    after = self.current.decode(message, data)
                    self.assertEqual(previous, before)
                    self.assertEqual(before_introduction, before)
                    self.assertEqual(before_subscription, before)
                    self.assertEqual(before_lan, before)
                    self.assertEqual(before_selector, before)
                    self.assertEqual(after, before)
                    self.assertEqual(after["schema_fingerprint"], "sha256:ccf9eb9e94212d571dabc615f59f701bb143c59f073ffca820f4e6f87f2e5a46")
                    pair.append(after)
                q, r = pair
                op = next(iter(q["execute"]))
                if op == "get_profile_lifecycle":
                    subscription = r.get("execute", {}).get(op, {}).get("subscription", {})
                    self.assertNotIn("source_id", subscription)
                    self.assertNotIn("trusted_lan_https", subscription)
                tag = next(tag for tag,f in self.current.messages["netpilot.v1.ExecuteRequest"].items() if f["name"] == op)
                self.assertIn(tag, operations)
                self.assertEqual(q["request_id"], r["request_id"])
                count += 1
        self.assertEqual(count, 225)

    def test_8232_proxy_to_direct_captures_keep_their_original_envelopes(self):
        captures = ROOT / "ui/flutter/test/fixtures/persistent_proxy_to_direct"
        for stem in ("active", "apply", "empty", "inactive", "preview", "revoke", "used"):
            pair = []
            for side, message in (("request", "RequestEnvelope"), ("response", "ResponseEnvelope")):
                with self.subTest(stem=stem, side=side):
                    data = (captures / f"{stem}.{side}.pb").read_bytes()
                    original = self.pre_address.decode(message, data)
                    self.assertEqual(original["schema_fingerprint"], self.pre_address.fingerprint)
                    self.assertEqual(self.current.decode(message, data), original)
                    pair.append(original)
            self.assertEqual(pair[0]["request_id"], pair[1]["request_id"])

if __name__ == "__main__": unittest.main()
