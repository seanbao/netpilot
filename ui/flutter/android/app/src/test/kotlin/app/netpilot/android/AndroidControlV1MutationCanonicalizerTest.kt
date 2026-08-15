package app.netpilot.android

import app.netpilot.contract.v1.ActivateProfileRequest
import app.netpilot.contract.v1.AdoptLegacyRoutingPolicyAuthorityRequest
import app.netpilot.contract.v1.BuiltInPolicyRef
import app.netpilot.contract.v1.ClearAllDecisionCache
import app.netpilot.contract.v1.ClearDecisionCacheRequest
import app.netpilot.contract.v1.ClearRuntimeDiagnosticsRequest
import app.netpilot.contract.v1.DecisionCacheMatch
import app.netpilot.contract.v1.DeleteProfileRequest
import app.netpilot.contract.v1.DeleteRuleOverlayRequest
import app.netpilot.contract.v1.ExecuteRequest
import app.netpilot.contract.v1.HostStateVersion
import app.netpilot.contract.v1.InitialRoutingPolicySelection
import app.netpilot.contract.v1.PathRef
import app.netpilot.contract.v1.PathType
import app.netpilot.contract.v1.ProfileCatalogMutationOwner
import app.netpilot.contract.v1.ProfileContentDescriptor
import app.netpilot.contract.v1.ProfileSummary
import app.netpilot.contract.v1.RenameProfileRequest
import app.netpilot.contract.v1.RestoreDecisionCacheRequest
import app.netpilot.contract.v1.RuleOverlayCommand
import app.netpilot.contract.v1.RuntimeLogLevel
import app.netpilot.contract.v1.RuntimeMatchKind
import app.netpilot.contract.v1.RuntimePolicyCommand
import app.netpilot.contract.v1.RuntimeStrategy
import app.netpilot.contract.v1.RoutingPolicyReconcileDecision
import app.netpilot.contract.v1.SelectBuiltInPolicyCommand
import app.netpilot.contract.v1.SaveProfileRequest
import app.netpilot.contract.v1.StateVersion
import app.netpilot.contract.v1.UpdateRuleOverlayCommand
import app.netpilot.contract.v1.UpsertRuleOverlayRequest
import app.netpilot.contract.v1.UpsertRuntimePolicyRequest
import app.netpilot.contract.v1.UpsertCustomRoutingPolicyCommand
import java.io.File
import java.security.MessageDigest
import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Test

class AndroidControlV1MutationCanonicalizerTest {
    @Test
    fun `all ten mutation fingerprints match the shared Go and Dart fixtures`() {
        val direct = PathRef.newBuilder().setType(PathType.PATH_TYPE_DIRECT).build()
        val renameOwner = profileOwner(7, "saved.yaml")
        val deleteOwner = profileOwner(8, "renamed.yaml")
        val cases = listOf(
            Golden(
                "save_profile",
                ExecuteRequest.newBuilder().setSaveProfile(
                    SaveProfileRequest.newBuilder()
                        .setSourceName("saved.yaml")
                        .setContentDescriptor(
                            ProfileContentDescriptor.newBuilder()
                                .setContentSizeBytes(22)
                                .setContentSha256(
                                    "sha256:26bf6b226900b7b282d274c5c4970d7c5bde292529454a928ee50341cb33c276",
                                ),
                        ),
                ).build(),
                """{"content_descriptor":{"content_sha256":"sha256:26bf6b226900b7b282d274c5c4970d7c5bde292529454a928ee50341cb33c276","content_size_bytes":22},"source_name":"saved.yaml"}""",
            ),
            Golden(
                "activate_profile",
                ExecuteRequest.newBuilder().setActivateProfile(
                    ActivateProfileRequest.newBuilder().setProfileId("profile-saved"),
                ).build(),
                """{"profile_id":"profile-saved"}""",
            ),
            Golden(
                "rename_profile",
                ExecuteRequest.newBuilder().setRenameProfile(
                    RenameProfileRequest.newBuilder()
                        .setProfileId("profile-saved")
                        .setSourceName("renamed.yaml")
                        .setOwner(renameOwner),
                ).build(),
                "{" +
                    "\"owner\":{" +
                    "\"catalog_active_profile_id\":\"profile-saved\"," +
                    "\"catalog_state_version\":{" +
                    "\"generation\":7," +
                    "\"lineage\":\"s1:11111111111111111111111111111111\"}," +
                    "\"summary\":{" +
                    "\"active\":true," +
                    "\"content_sha256\":\"sha256:26bf6b226900b7b282d274c5c4970d7c5bde292529454a928ee50341cb33c276\"," +
                    "\"content_size_bytes\":22," +
                    "\"engine\":\"mihomo\"," +
                    "\"id\":\"profile-saved\"," +
                    "\"imported_unix_seconds\":1735689600," +
                    "\"source_name\":\"saved.yaml\"," +
                    "\"updated_unix_seconds\":1735689600}}," +
                    "\"profile_id\":\"profile-saved\"," +
                    "\"source_name\":\"renamed.yaml\"}",
            ),
            Golden(
                "delete_profile",
                ExecuteRequest.newBuilder().setDeleteProfile(
                    DeleteProfileRequest.newBuilder()
                        .setProfileId("profile-saved")
                        .setOwner(deleteOwner),
                ).build(),
                "{" +
                    "\"owner\":{" +
                    "\"catalog_active_profile_id\":\"profile-saved\"," +
                    "\"catalog_state_version\":{" +
                    "\"generation\":8," +
                    "\"lineage\":\"s1:11111111111111111111111111111111\"}," +
                    "\"summary\":{" +
                    "\"active\":true," +
                    "\"content_sha256\":\"sha256:26bf6b226900b7b282d274c5c4970d7c5bde292529454a928ee50341cb33c276\"," +
                    "\"content_size_bytes\":22," +
                    "\"engine\":\"mihomo\"," +
                    "\"id\":\"profile-saved\"," +
                    "\"imported_unix_seconds\":1735689600," +
                    "\"source_name\":\"renamed.yaml\"," +
                    "\"updated_unix_seconds\":1735689600}}," +
                    "\"profile_id\":\"profile-saved\"}",
            ),
            Golden(
                "upsert_runtime_policy",
                ExecuteRequest.newBuilder().setUpsertRuntimePolicy(
                    UpsertRuntimePolicyRequest.newBuilder()
                        .setProfileId("profile-home")
                        .setPolicy(
                            RuntimePolicyCommand.newBuilder()
                                .setEnabled(true)
                                .addCandidatePaths(direct)
                                .setStrategy(RuntimeStrategy.RUNTIME_STRATEGY_BALANCED)
                                .setLogLevel(RuntimeLogLevel.RUNTIME_LOG_LEVEL_INFO)
                                .setCacheTtlSeconds(604_800)
                                .setSuspectThreshold(2)
                                .setProbeTimeoutMs(5_000)
                                .setProbeExpected("auto")
                                .setBandwidthBytes(524_288),
                        ),
                ).build(),
                "{" +
                    "\"policy\":{" +
                    "\"bandwidth_bytes\":524288," +
                    "\"cache_ttl_seconds\":604800," +
                    "\"candidate_paths\":[{\"type\":\"PATH_TYPE_DIRECT\"}]," +
                    "\"enabled\":true," +
                    "\"log_level\":\"RUNTIME_LOG_LEVEL_INFO\"," +
                    "\"probe_expected\":\"auto\"," +
                    "\"probe_timeout_ms\":5000," +
                    "\"strategy\":\"RUNTIME_STRATEGY_BALANCED\"," +
                    "\"suspect_threshold\":2}," +
                    "\"profile_id\":\"profile-home\"}",
            ),
            Golden(
                "upsert_rule_overlay",
                ExecuteRequest.newBuilder().setUpsertRuleOverlay(
                    UpsertRuleOverlayRequest.newBuilder()
                        .setProfileId("profile-home")
                        .setCreate(
                            RuleOverlayCommand.newBuilder()
                                .setName("Example")
                                .setEnabled(true)
                                .setKind(RuntimeMatchKind.RUNTIME_MATCH_KIND_DOMAIN_SUFFIX)
                                .setValue("example.com")
                                .addCandidatePaths(direct)
                                .setStrategy(RuntimeStrategy.RUNTIME_STRATEGY_MANUAL_ORDER)
                                .setCacheTtlSeconds(604_800)
                                .setFixedPath(direct),
                        ),
                ).build(),
                "{" +
                    "\"create\":{" +
                    "\"cache_ttl_seconds\":604800," +
                    "\"candidate_paths\":[{\"type\":\"PATH_TYPE_DIRECT\"}]," +
                    "\"enabled\":true," +
                    "\"fixed_path\":{\"type\":\"PATH_TYPE_DIRECT\"}," +
                    "\"kind\":\"RUNTIME_MATCH_KIND_DOMAIN_SUFFIX\"," +
                    "\"name\":\"Example\"," +
                    "\"strategy\":\"RUNTIME_STRATEGY_MANUAL_ORDER\"," +
                    "\"value\":\"example.com\"}," +
                    "\"profile_id\":\"profile-home\"}",
            ),
            Golden(
                "delete_rule_overlay",
                ExecuteRequest.newBuilder().setDeleteRuleOverlay(
                    DeleteRuleOverlayRequest.newBuilder()
                        .setProfileId("profile-home")
                        .setRuleId("rule-example"),
                ).build(),
                """{"profile_id":"profile-home","rule_id":"rule-example"}""",
            ),
            Golden(
                "clear_decision_cache",
                ExecuteRequest.newBuilder().setClearDecisionCache(
                    ClearDecisionCacheRequest.newBuilder()
                        .setProfileId("profile-home")
                        .setMatch(
                            DecisionCacheMatch.newBuilder()
                                .setMatchKind(RuntimeMatchKind.RUNTIME_MATCH_KIND_DOMAIN)
                                .setMatchValue("example.com"),
                        ),
                ).build(),
                "{" +
                    "\"match\":{" +
                    "\"match_kind\":\"RUNTIME_MATCH_KIND_DOMAIN\"," +
                    "\"match_value\":\"example.com\"}," +
                    "\"profile_id\":\"profile-home\"}",
            ),
            Golden(
                "restore_decision_cache",
                ExecuteRequest.newBuilder().setRestoreDecisionCache(
                    RestoreDecisionCacheRequest.newBuilder()
                        .setProfileId("profile-home")
                        .setRuntimeChangeId("change-clear-example"),
                ).build(),
                "{" +
                    "\"profile_id\":\"profile-home\"," +
                    "\"runtime_change_id\":\"change-clear-example\"}",
            ),
            Golden(
                "clear_runtime_diagnostics",
                ExecuteRequest.newBuilder().setClearRuntimeDiagnostics(
                    ClearRuntimeDiagnosticsRequest.newBuilder().setProfileId("profile-home"),
                ).build(),
                """{"profile_id":"profile-home"}""",
            ),
        )

        cases.forEach { golden ->
            val actual = AndroidControlV1MutationCanonicalizer.canonicalize(golden.request)
            assertEquals("${golden.operation} canonical JSON", golden.canonicalJSON, actual.canonicalJSON)
            assertEquals(
                "${golden.operation} fixture fingerprint",
                fixtureFingerprint(golden.operation),
                actual.fingerprint,
            )
        }
    }

    @Test
    fun `save profile canonicalization includes routing policy creation and reconcile fields`() {
        val contentSHA256 =
            "sha256:26bf6b226900b7b282d274c5c4970d7c5bde292529454a928ee50341cb33c276"
        val initial = ExecuteRequest.newBuilder().setSaveProfile(
            SaveProfileRequest.newBuilder()
                .setSourceName("saved.yaml")
                .setContentDescriptor(
                    ProfileContentDescriptor.newBuilder()
                        .setContentSizeBytes(22)
                        .setContentSha256(contentSHA256),
                )
                .setInitialRoutingPolicy(
                    InitialRoutingPolicySelection.newBuilder()
                        .setBuiltIn(
                            SelectBuiltInPolicyCommand.newBuilder()
                                .setRef(
                                    BuiltInPolicyRef.newBuilder()
                                        .setId("smart-balanced-v1")
                                        .setVersion(1),
                                )
                                .setExpectedProfileContentSha256(contentSHA256),
                        ),
                ),
        ).build()
        val expectedInitial =
            "{" +
                "\"content_descriptor\":{" +
                "\"content_sha256\":\"$contentSHA256\"," +
                "\"content_size_bytes\":22}," +
                "\"initial_routing_policy\":{" +
                "\"built_in\":{" +
                "\"expected_profile_content_sha256\":\"$contentSHA256\"," +
                "\"ref\":{" +
                "\"id\":\"smart-balanced-v1\",\"version\":1}}}," +
                "\"source_name\":\"saved.yaml\"}"
        val initialCanonical = AndroidControlV1MutationCanonicalizer.canonicalize(initial)
        assertEquals(expectedInitial, initialCanonical.canonicalJSON)
        assertEquals(
            "sha256:3112f54d8ceddf4cc0256cc0a46252177dc887093a19a84ef4985dc0ab3558e5",
            initialCanonical.fingerprint,
        )

        val currentPolicySHA256 =
            "sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
        val reconcile = ExecuteRequest.newBuilder().setSaveProfile(
            SaveProfileRequest.newBuilder()
                .setSourceName("updated.yaml")
                .setContentDescriptor(
                    ProfileContentDescriptor.newBuilder()
                        .setContentSizeBytes(22)
                        .setContentSha256(contentSHA256),
                )
                .setProfileId("profile-saved")
                .setExpectedProfileContentSha256(contentSHA256)
                .setRoutingPolicyReconcile(
                    RoutingPolicyReconcileDecision.newBuilder()
                        .setAcknowledgeCustomNeedsAttention(true)
                        .setExpectedCurrentPolicySha256(currentPolicySHA256),
                ),
        ).build()
        assertEquals(
            "{" +
                "\"content_descriptor\":{" +
                "\"content_sha256\":\"$contentSHA256\"," +
                "\"content_size_bytes\":22}," +
                "\"expected_profile_content_sha256\":\"$contentSHA256\"," +
                "\"profile_id\":\"profile-saved\"," +
                "\"routing_policy_reconcile\":{" +
                "\"acknowledge_custom_needs_attention\":true," +
                "\"expected_current_policy_sha256\":\"$currentPolicySHA256\"}," +
                "\"source_name\":\"updated.yaml\"}",
            AndroidControlV1MutationCanonicalizer.canonicalize(reconcile).canonicalJSON,
        )
    }

    @Test
    fun `recursive serializer preserves scalar presence unsigned values and oneof messages`() {
        val namedPath = PathRef.newBuilder()
            .setType(PathType.PATH_TYPE_PROXY_GROUP)
            .setName("Proxy<&>")
            .build()
        val update = ExecuteRequest.newBuilder().setUpsertRuleOverlay(
            UpsertRuleOverlayRequest.newBuilder()
                .setProfileId("profile")
                .setUpdate(
                    UpdateRuleOverlayCommand.newBuilder()
                        .setRuleId("rule")
                        .setRule(
                            RuleOverlayCommand.newBuilder()
                                .setEnabled(false)
                                .setKindValue(999)
                                .setValue("line\u2028")
                                .addCandidatePaths(namedPath)
                                .setStrategy(RuntimeStrategy.RUNTIME_STRATEGY_BALANCED)
                                .setCacheTtlSeconds(-1L),
                        ),
                ),
        ).build()
        assertEquals(
            "{" +
                "\"profile_id\":\"profile\"," +
                "\"update\":{" +
                "\"rule\":{" +
                "\"cache_ttl_seconds\":18446744073709551615," +
                "\"candidate_paths\":[{" +
                "\"name\":\"Proxy\\u003c\\u0026\\u003e\"," +
                "\"type\":\"PATH_TYPE_PROXY_GROUP\"}]," +
                "\"enabled\":false," +
                "\"kind\":999," +
                "\"strategy\":\"RUNTIME_STRATEGY_BALANCED\"," +
                "\"value\":\"line\\u2028\"}," +
                "\"rule_id\":\"rule\"}}",
            AndroidControlV1MutationCanonicalizer.canonicalize(update).canonicalJSON,
        )

        val clearAll = ExecuteRequest.newBuilder().setClearDecisionCache(
            ClearDecisionCacheRequest.newBuilder()
                .setProfileId("profile")
                .setAll(ClearAllDecisionCache.getDefaultInstance()),
        ).build()
        assertEquals(
            """{"all":{},"profile_id":"profile"}""",
            AndroidControlV1MutationCanonicalizer.canonicalize(clearAll).canonicalJSON,
        )
    }

    @Test
    fun `legacy ownerless profile mutations retain their historical fingerprint`() {
        val rename = ExecuteRequest.newBuilder().setRenameProfile(
            RenameProfileRequest.newBuilder()
                .setProfileId("profile-saved")
                .setSourceName("renamed.yaml"),
        ).build()
        val delete = ExecuteRequest.newBuilder().setDeleteProfile(
            DeleteProfileRequest.newBuilder().setProfileId("profile-saved"),
        ).build()

        assertEquals(
            """{"profile_id":"profile-saved","source_name":"renamed.yaml"}""",
            AndroidControlV1MutationCanonicalizer.canonicalize(rename).canonicalJSON,
        )
        assertEquals(
            """{"profile_id":"profile-saved"}""",
            AndroidControlV1MutationCanonicalizer.canonicalize(delete).canonicalJSON,
        )
    }

    @Test
    fun `routing policy selections and adoption use the shared canonical vocabulary`() {
        val profileHash = "sha256:${"a".repeat(64)}"
        val policyHash = "sha256:${"b".repeat(64)}"
        val builtIn = ExecuteRequest.newBuilder().setUpsertRuntimePolicy(
            UpsertRuntimePolicyRequest.newBuilder()
                .setProfileId("profile-a")
                .setBuiltIn(
                    SelectBuiltInPolicyCommand.newBuilder()
                        .setExpectedCurrentPolicySha256(policyHash)
                        .setExpectedProfileContentSha256(profileHash)
                        .setRef(
                            BuiltInPolicyRef.newBuilder()
                                .setId("stable-v1")
                                .setVersion(1),
                        ),
                ),
        ).build()
        assertEquals(
            "{" +
                "\"built_in\":{" +
                "\"expected_current_policy_sha256\":\"$policyHash\"," +
                "\"expected_profile_content_sha256\":\"$profileHash\"," +
                "\"ref\":{\"id\":\"stable-v1\",\"version\":1}}," +
                "\"profile_id\":\"profile-a\"}",
            AndroidControlV1MutationCanonicalizer.canonicalize(builtIn).canonicalJSON,
        )

        val custom = ExecuteRequest.newBuilder().setUpsertRuntimePolicy(
            UpsertRuntimePolicyRequest.newBuilder()
                .setProfileId("profile-a")
                .setCustom(
                    UpsertCustomRoutingPolicyCommand.newBuilder()
                        .setDynamicRulesEnabled(false)
                        .setExpectedCurrentPolicySha256(policyHash)
                        .setExpectedProfileContentSha256(profileHash)
                        .setRuntimePolicy(
                            RuntimePolicyCommand.newBuilder()
                                .setEnabled(true)
                                .addCandidatePaths(
                                    PathRef.newBuilder().setType(PathType.PATH_TYPE_DIRECT),
                                )
                                .setStrategy(RuntimeStrategy.RUNTIME_STRATEGY_MANUAL_ORDER)
                                .setLogLevel(RuntimeLogLevel.RUNTIME_LOG_LEVEL_ERROR)
                                .setCacheTtlSeconds(3600)
                                .setSuspectThreshold(2)
                                .setProbeTimeoutMs(5000)
                                .setProbeExpected("auto")
                                .setBandwidthBytes(524288),
                        ),
                ),
        ).build()
        val customJSON = AndroidControlV1MutationCanonicalizer.canonicalize(custom).canonicalJSON
        assertEquals(true, customJSON.contains("\"dynamic_rules_enabled\":false"))
        assertEquals(true, customJSON.contains("\"runtime_policy\""))

        val adoption = ExecuteRequest.newBuilder().setAdoptLegacyRoutingPolicyAuthority(
            AdoptLegacyRoutingPolicyAuthorityRequest.newBuilder()
                .setExpectedCatalogStateVersion(
                    StateVersion.newBuilder()
                        .setGeneration(7)
                        .setLineage("s1:11111111111111111111111111111111"),
                )
                .setLegacySmartRouting(true)
                .setLegacyPreferencesGeneration(4)
                .setLegacyHostStateVersion(
                    HostStateVersion.newBuilder()
                        .setGeneration(9)
                        .setLineage("h1:22222222222222222222222222222222"),
                ),
        ).build()
        val canonical = AndroidControlV1MutationCanonicalizer.canonicalize(adoption)
        assertEquals(
            "{" +
                "\"expected_catalog_state_version\":{\"generation\":7,\"lineage\":\"s1:11111111111111111111111111111111\"}," +
                "\"legacy_host_state_version\":{\"generation\":9,\"lineage\":\"h1:22222222222222222222222222222222\"}," +
                "\"legacy_preferences_generation\":4," +
                "\"legacy_smart_routing\":true}",
            canonical.canonicalJSON,
        )
        assertEquals(
            fixtureFingerprint("adopt_legacy_routing_policy_authority"),
            canonical.fingerprint,
        )
    }

    @Test
    fun `Kotlin independently verifies the frozen Go policy hash fixture`() {
        val canonical = "{" +
            "\"built_in\":{\"id\":\"smart-balanced-v1\",\"version\":1}," +
            "\"dynamic_rules_enabled\":true," +
            "\"mode\":\"ROUTING_POLICY_MODE_BUILT_IN\"," +
            "\"profile_content_sha256\":\"sha256:${"a".repeat(64)}\"," +
            "\"profile_id\":\"profile-a\"," +
            "\"runtime_policy\":{" +
            "\"bandwidth_bytes\":524288," +
            "\"cache_ttl_seconds\":604800," +
            "\"candidate_paths\":[" +
            "{\"type\":\"PATH_TYPE_DIRECT\"}," +
            "{\"name\":\"AUTO\",\"type\":\"PATH_TYPE_PROXY_GROUP\"}," +
            "{\"name\":\"SELECT\",\"type\":\"PATH_TYPE_PROXY_GROUP\"}," +
            "{\"name\":\"node-a\",\"type\":\"PATH_TYPE_NODE\"}]," +
            "\"enabled\":true," +
            "\"log_level\":\"RUNTIME_LOG_LEVEL_ERROR\"," +
            "\"probe_expected\":\"auto\"," +
            "\"probe_timeout_ms\":5000," +
            "\"strategy\":\"RUNTIME_STRATEGY_BALANCED\"," +
            "\"suspect_threshold\":2}}"
        val hash = "sha256:" + MessageDigest.getInstance("SHA-256")
            .digest(canonical.toByteArray(Charsets.UTF_8))
            .toLowercaseHex()
        assertEquals(
            "sha256:53e4d752f3f0aa93d5f59a60aaeeedd228f626f3237fb934984e01952861af22",
            hash,
        )
    }

    private fun profileOwner(
        generation: Long,
        sourceName: String,
    ): ProfileCatalogMutationOwner = ProfileCatalogMutationOwner.newBuilder()
        .setCatalogActiveProfileId("profile-saved")
        .setCatalogStateVersion(
            StateVersion.newBuilder()
                .setGeneration(generation)
                .setLineage("s1:11111111111111111111111111111111"),
        )
        .setSummary(
            ProfileSummary.newBuilder()
                .setId("profile-saved")
                .setSourceName(sourceName)
                .setEngine("mihomo")
                .setImportedUnixSeconds(1_735_689_600)
                .setUpdatedUnixSeconds(1_735_689_600)
                .setContentSizeBytes(22)
                .setContentSha256(
                    "sha256:26bf6b226900b7b282d274c5c4970d7c5bde292529454a928ee50341cb33c276",
                )
                .setActive(true),
        )
        .build()

    private fun fixtureFingerprint(operation: String): String {
        val relative = "contracts/netpilot/v1/testdata/$operation/minimal.request.json"
        val root = generateSequence(
            File(requireNotNull(System.getProperty("user.dir"))).absoluteFile,
        ) { it.parentFile }
            .map { candidate -> File(candidate, relative) }
            .firstOrNull(File::isFile)
            ?: error("cannot locate shared contract fixture $relative")
        return JSONObject(root.readText()).getJSONObject("mutationRef").getString("payloadFingerprint")
    }

    private data class Golden(
        val operation: String,
        val request: ExecuteRequest,
        val canonicalJSON: String,
    )
}
