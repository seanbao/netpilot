package app.netpilot.android

import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
import app.netpilot.contract.v1.MetricSample
import app.netpilot.contract.v1.PathRef
import app.netpilot.contract.v1.PathType
import app.netpilot.contract.v1.RuleOverlayCommand
import app.netpilot.contract.v1.RuntimeLogLevel
import app.netpilot.contract.v1.RuntimeConfigResponse
import app.netpilot.contract.v1.RuntimeMatchKind
import app.netpilot.contract.v1.RuntimePolicyCommand
import app.netpilot.contract.v1.RuntimeStrategy
import java.util.UUID
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith

@RunWith(AndroidJUnit4::class)
class NetpilotBridgeInstrumentedTest {
    @Test
    fun goMobileImportAndCompileReturnValidResults() {
        val context = InstrumentationRegistry.getInstrumentation().targetContext
        AndroidNetpilotCoreRuntime.ensureInitialized(context)
        val binary = CoreControlV1ConnectedTestClient(context)
        val imported = binary.importProfile("instrumented", sampleConfig).profile

        assertTrue(imported.nodesList.any { it.displayName == "demo-ss-1" })
        assertTrue(imported.nodesList.any { it.displayName == "demo-vmess-1" })

        val importedProfileID = imported.id
        val savedProfileID = binary.saveProfile("instrumented", sampleConfig).profileId
        assertEquals(importedProfileID, savedProfileID)
        val compileResponse = ProductionControlV1ConnectedTestClient(context).prepareTunnelArtifact(
            profileID = savedProfileID,
            minimumStateVersion = TypedRuntimeTestClient(context).runtimeStateVersion(savedProfileID),
        )

        assertTrue(compileResponse.toString(), compileResponse.configHash.isNotBlank())
        assertTrue(compileResponse.configYaml, compileResponse.configYaml.contains("proxies:"))
    }

    @Test
    fun goMobileCompileMihomoPreservesEngineManagedRuleProviders() {
        val context = InstrumentationRegistry.getInstrumentation().targetContext
        val profileID = CoreControlV1ConnectedTestClient(context)
            .saveProfile("instrumented-realistic", realisticConfig)
            .profileId
        val artifact = ProductionControlV1ConnectedTestClient(context).prepareTunnelArtifact(
            profileID = profileID,
            minimumStateVersion = TypedRuntimeTestClient(context).runtimeStateVersion(profileID),
        )

        val config = artifact.configYaml
        assertTrue(config, config.contains("type: vless"))
        assertTrue(config, config.contains("reality-opts:"))
        assertTrue(config, config.contains("type: anytls"))
        assertTrue(config, config.contains("type: hysteria2"))
        assertTrue(config, config.contains("rule-providers:"))
        assertTrue(config, config.contains("raw.githubusercontent.com"))
        assertTrue(config, config.contains("RULE-SET,private-ip,DIRECT"))
    }

    @Test
    fun goMobileRuntimeRulesGenerateDecisionCaches() {
        val context = InstrumentationRegistry.getInstrumentation().targetContext
        val runtime = TypedRuntimeTestClient(context)
        val binary = CoreControlV1ConnectedTestClient(context)
        val profileID = binary
            .saveProfile("instrumented-runtime", realisticConfig)
            .profileId

        runtime.upsertRuntimePolicy(
            profileID,
            runtimePolicy(
                strategy = RuntimeStrategy.RUNTIME_STRATEGY_MANUAL_ORDER,
                candidatePaths = listOf(
                    typedPath(PathType.PATH_TYPE_DIRECT),
                    typedPath(PathType.PATH_TYPE_PROXY_GROUP, "Proxy"),
                ),
            ),
        )
        runtime.createRule(
            profileID,
            runtimeRule(
                name = "direct-fallback-proxy",
                kind = RuntimeMatchKind.RUNTIME_MATCH_KIND_DOMAIN,
                value = "docs.example.net",
                strategy = RuntimeStrategy.RUNTIME_STRATEGY_MANUAL_ORDER,
                candidatePaths = listOf(
                    typedPath(PathType.PATH_TYPE_DIRECT),
                    typedPath(PathType.PATH_TYPE_PROXY_GROUP, "Proxy"),
                ),
            ),
        )
        val beforeDocs = runtime.runtimeStateVersion(profileID)
        binary.reportMetricSamples(
            profileID,
            listOf(
                metric(
                    matchValue = "docs.example.net",
                    path = path("direct"),
                    success = false,
                ),
                metric(
                    matchValue = "docs.example.net",
                    path = path("proxy_group", "Proxy"),
                    success = true,
                    latencyMS = 86,
                    throughputBPS = 8_000_000,
                ),
            ),
        )
        var config = runtime.awaitRuntimeConfigAfter(
            profileID,
            beforeDocs,
            "typed decision cache for docs.example.net",
        ) { snapshot ->
            snapshot.decisionCacheList.any {
                it.matchKind == "DOMAIN" && it.matchValue == "docs.example.net"
            }
        }
        assertCachePath(config, "DOMAIN", "docs.example.net", PathType.PATH_TYPE_PROXY_GROUP, "Proxy")

        runtime.createRule(
            profileID,
            runtimeRule(
                name = "proxy-fallback-direct",
                kind = RuntimeMatchKind.RUNTIME_MATCH_KIND_DOMAIN,
                value = "bank.example.cn",
                strategy = RuntimeStrategy.RUNTIME_STRATEGY_LATENCY_FIRST,
                candidatePaths = listOf(
                    typedPath(PathType.PATH_TYPE_PROXY_GROUP, "Proxy"),
                    typedPath(PathType.PATH_TYPE_DIRECT),
                ),
            ),
        )
        val beforeBank = runtime.runtimeStateVersion(profileID)
        binary.reportMetricSamples(
            profileID,
            listOf(
                metric(
                    matchValue = "bank.example.cn",
                    path = path("proxy_group", "Proxy"),
                    success = false,
                ),
                metric(
                    matchValue = "bank.example.cn",
                    path = path("direct"),
                    success = true,
                    latencyMS = 18,
                    throughputBPS = 6_000_000,
                ),
            ),
        )
        config = runtime.awaitRuntimeConfigAfter(
            profileID,
            beforeBank,
            "typed decision cache for bank.example.cn",
        ) { snapshot ->
            snapshot.decisionCacheList.any {
                it.matchKind == "DOMAIN" && it.matchValue == "bank.example.cn"
            }
        }
        assertCachePath(config, "DOMAIN", "bank.example.cn", PathType.PATH_TYPE_DIRECT, "")

        runtime.createRule(
            profileID,
            runtimeRule(
                name = "download-bandwidth",
                kind = RuntimeMatchKind.RUNTIME_MATCH_KIND_DOMAIN_SUFFIX,
                value = "download.example",
                strategy = RuntimeStrategy.RUNTIME_STRATEGY_BANDWIDTH_FIRST,
                candidatePaths = listOf(
                    typedPath(PathType.PATH_TYPE_NODE, "demo-anytls"),
                    typedPath(PathType.PATH_TYPE_NODE, "demo-hysteria2"),
                ),
            ),
        )
        val beforeDownload = runtime.runtimeStateVersion(profileID)
        binary.reportMetricSamples(
            profileID,
            listOf(
                metric(
                    matchValue = "assets.download.example",
                    path = path("node", "demo-anytls"),
                    success = true,
                    latencyMS = 20,
                    throughputBPS = 9_000_000,
                ),
                metric(
                    matchValue = "assets.download.example",
                    path = path("node", "demo-hysteria2"),
                    success = true,
                    latencyMS = 95,
                    throughputBPS = 52_000_000,
                ),
            ),
        )
        config = runtime.awaitRuntimeConfigAfter(
            profileID,
            beforeDownload,
            "typed decision cache for assets.download.example",
        ) { snapshot ->
            snapshot.decisionCacheList.any {
                it.matchKind == "DOMAIN" && it.matchValue == "assets.download.example"
            }
        }
        assertCachePath(
            config,
            "DOMAIN",
            "assets.download.example",
            PathType.PATH_TYPE_NODE,
            "demo-hysteria2",
        )

        val minimum = runtime.runtimeStateVersion(profileID)
        val artifact = runtime.prepareTunnelArtifact(profileID, minimum)
        assertTrue(artifact.sourceStateVersion.covers(minimum))
        assertTrue(artifact.configHash.matches(Regex("[0-9a-f]{64}")))
        val generated = artifact.config
        assertTrue(generated, generated.contains(""""domain": ["""))
        assertTrue(generated, generated.contains(""""docs.example.net""""))
        assertTrue(generated, generated.contains(""""bank.example.cn""""))
        assertTrue(generated, generated.contains(""""assets.download.example""""))
        assertTrue(generated, generated.contains(""""outbound": "Proxy""""))
        assertTrue(generated, generated.contains(""""outbound": "direct""""))
        assertTrue(generated, generated.contains(""""outbound": "demo-hysteria2""""))
    }

    @Test
    fun goMobileRealisticFixtureCoversRuntimeFallbackScenarios() {
        val context = InstrumentationRegistry.getInstrumentation().targetContext
        val runtime = TypedRuntimeTestClient(context)
        val binary = CoreControlV1ConnectedTestClient(context)
        val content = loadAsset("realistic.yaml")
        val profileID = binary
            .saveProfile("android-realistic-fixture", content)
            .profileId
        val runtimeConfig = runtime.runtimeConfig(profileID)
        val availablePaths = runtimeConfig.availablePathsList
        assertContainsPath(availablePaths, PathType.PATH_TYPE_DIRECT, "")
        assertContainsPath(availablePaths, PathType.PATH_TYPE_PROXY_GROUP, "Auto")
        assertContainsPath(availablePaths, PathType.PATH_TYPE_PROXY_GROUP, "OpenAI")
        assertContainsPath(availablePaths, PathType.PATH_TYPE_PROXY_GROUP, "Proxy")
        assertContainsPath(availablePaths, PathType.PATH_TYPE_NODE, "tokyo-hysteria2")
        assertContainsPath(availablePaths, PathType.PATH_TYPE_NODE, "香港 VPS Hysteria2")

        runtime.upsertRuntimePolicy(
            profileID,
            runtimePolicy(
                strategy = RuntimeStrategy.RUNTIME_STRATEGY_MANUAL_ORDER,
                candidatePaths = listOf(
                    typedPath(PathType.PATH_TYPE_DIRECT),
                    typedPath(PathType.PATH_TYPE_PROXY_GROUP, "Proxy"),
                    typedPath(PathType.PATH_TYPE_PROXY_GROUP, "OpenAI"),
                ),
            ),
        )

        runtime.createRule(
            profileID,
            runtimeRule(
                name = "realistic-direct-fallback-proxy",
                kind = RuntimeMatchKind.RUNTIME_MATCH_KIND_DOMAIN,
                value = "docs.example.net",
                strategy = RuntimeStrategy.RUNTIME_STRATEGY_MANUAL_ORDER,
                candidatePaths = listOf(
                    typedPath(PathType.PATH_TYPE_DIRECT),
                    typedPath(PathType.PATH_TYPE_PROXY_GROUP, "Proxy"),
                ),
            ),
        )
        val beforeDocs = runtime.runtimeStateVersion(profileID)
        binary.reportMetricSamples(
            profileID,
            listOf(
                metric("docs.example.net", path("direct"), success = false),
                metric(
                    "docs.example.net",
                    path("proxy_group", "Proxy"),
                    success = true,
                    latencyMS = 86,
                    throughputBPS = 8_000_000,
                ),
            ),
        )
        var config = runtime.awaitRuntimeConfigAfter(
            profileID,
            beforeDocs,
            "typed decision cache for docs.example.net",
        ) { snapshot ->
            snapshot.decisionCacheList.any {
                it.matchKind == "DOMAIN" && it.matchValue == "docs.example.net"
            }
        }
        assertCachePath(config, "DOMAIN", "docs.example.net", PathType.PATH_TYPE_PROXY_GROUP, "Proxy")

        runtime.createRule(
            profileID,
            runtimeRule(
                name = "realistic-proxy-fallback-direct",
                kind = RuntimeMatchKind.RUNTIME_MATCH_KIND_DOMAIN,
                value = "bank.example.cn",
                strategy = RuntimeStrategy.RUNTIME_STRATEGY_LATENCY_FIRST,
                candidatePaths = listOf(
                    typedPath(PathType.PATH_TYPE_PROXY_GROUP, "Proxy"),
                    typedPath(PathType.PATH_TYPE_DIRECT),
                ),
            ),
        )
        val beforeBank = runtime.runtimeStateVersion(profileID)
        binary.reportMetricSamples(
            profileID,
            listOf(
                metric("bank.example.cn", path("proxy_group", "Proxy"), success = false),
                metric(
                    "bank.example.cn",
                    path("direct"),
                    success = true,
                    latencyMS = 18,
                    throughputBPS = 6_000_000,
                ),
            ),
        )
        config = runtime.awaitRuntimeConfigAfter(
            profileID,
            beforeBank,
            "typed decision cache for bank.example.cn",
        ) { snapshot ->
            snapshot.decisionCacheList.any {
                it.matchKind == "DOMAIN" && it.matchValue == "bank.example.cn"
            }
        }
        assertCachePath(config, "DOMAIN", "bank.example.cn", PathType.PATH_TYPE_DIRECT, "")

        runtime.createRule(
            profileID,
            runtimeRule(
                name = "realistic-proxy-group-fallback",
                kind = RuntimeMatchKind.RUNTIME_MATCH_KIND_DOMAIN,
                value = "vendor-api.example",
                strategy = RuntimeStrategy.RUNTIME_STRATEGY_MANUAL_ORDER,
                candidatePaths = listOf(
                    typedPath(PathType.PATH_TYPE_PROXY_GROUP, "OpenAI"),
                    typedPath(PathType.PATH_TYPE_PROXY_GROUP, "Proxy"),
                    typedPath(PathType.PATH_TYPE_DIRECT),
                ),
            ),
        )
        val beforeVendor = runtime.runtimeStateVersion(profileID)
        binary.reportMetricSamples(
            profileID,
            listOf(
                metric("vendor-api.example", path("proxy_group", "OpenAI"), success = false),
                metric(
                    "vendor-api.example",
                    path("proxy_group", "Proxy"),
                    success = true,
                    latencyMS = 75,
                    throughputBPS = 9_000_000,
                ),
            ),
        )
        config = runtime.awaitRuntimeConfigAfter(
            profileID,
            beforeVendor,
            "typed decision cache for vendor-api.example",
        ) { snapshot ->
            snapshot.decisionCacheList.any {
                it.matchKind == "DOMAIN" && it.matchValue == "vendor-api.example"
            }
        }
        assertCachePath(config, "DOMAIN", "vendor-api.example", PathType.PATH_TYPE_PROXY_GROUP, "Proxy")

        runtime.createRule(
            profileID,
            runtimeRule(
                name = "realistic-download-bandwidth",
                kind = RuntimeMatchKind.RUNTIME_MATCH_KIND_DOMAIN_SUFFIX,
                value = "download.example",
                strategy = RuntimeStrategy.RUNTIME_STRATEGY_BANDWIDTH_FIRST,
                candidatePaths = listOf(
                    typedPath(PathType.PATH_TYPE_PROXY_GROUP, "Auto"),
                    typedPath(PathType.PATH_TYPE_NODE, "香港 VPS Hysteria2"),
                    typedPath(PathType.PATH_TYPE_NODE, "tokyo-hysteria2"),
                ),
            ),
        )
        val beforeDownload = runtime.runtimeStateVersion(profileID)
        binary.reportMetricSamples(
            profileID,
            listOf(
                metric(
                    "download.example",
                    path("node", "tokyo-hysteria2"),
                    success = true,
                    latencyMS = 90,
                    throughputBPS = 12_000_000,
                    matchKind = "DOMAIN-SUFFIX",
                ),
                metric(
                    "download.example",
                    path("node", "香港 VPS Hysteria2"),
                    success = true,
                    latencyMS = 110,
                    throughputBPS = 52_000_000,
                    matchKind = "DOMAIN-SUFFIX",
                ),
            ),
        )
        config = runtime.awaitRuntimeConfigAfter(
            profileID,
            beforeDownload,
            "typed decision cache for download.example",
        ) { snapshot ->
            snapshot.decisionCacheList.any {
                it.matchKind == "DOMAIN-SUFFIX" && it.matchValue == "download.example"
            }
        }
        assertCachePath(
            config,
            "DOMAIN-SUFFIX",
            "download.example",
            PathType.PATH_TYPE_NODE,
            "香港 VPS Hysteria2",
        )

        val minimum = runtime.runtimeStateVersion(profileID)
        val artifact = runtime.prepareTunnelArtifact(profileID, minimum)
        assertTrue(artifact.sourceStateVersion.covers(minimum))
        assertTrue(artifact.configHash.matches(Regex("[0-9a-f]{64}")))
        val generated = artifact.config
        assertTrue(generated, generated.contains(""""domain": ["""))
        assertTrue(generated, generated.contains(""""domain_suffix": ["""))
        assertTrue(generated, generated.contains(""""docs.example.net""""))
        assertTrue(generated, generated.contains(""""bank.example.cn""""))
        assertTrue(generated, generated.contains(""""vendor-api.example""""))
        assertTrue(generated, generated.contains("""".download.example""""))
        assertTrue(generated, generated.contains(""""outbound": "Proxy""""))
        assertTrue(generated, generated.contains(""""outbound": "direct""""))
        assertTrue(generated, generated.contains(""""outbound": "香港 VPS Hysteria2""""))
        assertTrue(generated, !generated.contains("raw.githubusercontent.com"))
        assertTrue(generated, !generated.contains(""""rule_set": ["""))
    }

    private fun typedPath(type: PathType, name: String = ""): PathRef = PathRef.newBuilder()
        .setType(type)
        .setName(name)
        .build()

    private fun runtimePolicy(
        strategy: RuntimeStrategy,
        candidatePaths: List<PathRef>,
    ): RuntimePolicyCommand = RuntimePolicyCommand.newBuilder()
        .setEnabled(true)
        .addAllCandidatePaths(candidatePaths)
        .setStrategy(strategy)
        .setLogLevel(RuntimeLogLevel.RUNTIME_LOG_LEVEL_ERROR)
        .setCacheTtlSeconds(DEFAULT_CACHE_TTL_SECONDS)
        .setSuspectThreshold(2)
        .setProbeTimeoutMs(5_000)
        .setProbeExpected("auto")
        .setBandwidthBytes(512 * 1_024L)
        .build()

    private fun runtimeRule(
        name: String,
        kind: RuntimeMatchKind,
        value: String,
        strategy: RuntimeStrategy,
        candidatePaths: List<PathRef>,
    ): RuleOverlayCommand = RuleOverlayCommand.newBuilder()
        .setName(name)
        .setEnabled(true)
        .setKind(kind)
        .setValue(value)
        .addAllCandidatePaths(candidatePaths)
        .setStrategy(strategy)
        .setCacheTtlSeconds(DEFAULT_CACHE_TTL_SECONDS)
        .build()

    private fun path(type: String, name: String = ""): PathRef = PathRef.newBuilder()
        .setType(
            when (type) {
                "direct" -> PathType.PATH_TYPE_DIRECT
                "proxy_group" -> PathType.PATH_TYPE_PROXY_GROUP
                "node" -> PathType.PATH_TYPE_NODE
                else -> error("unsupported test path type: $type")
            },
        )
        .setName(name)
        .build()

    private fun metric(
        matchValue: String,
        path: PathRef,
        success: Boolean,
        latencyMS: Int = 0,
        throughputBPS: Int = 0,
        matchKind: String = "DOMAIN",
    ): MetricSample = MetricSample.newBuilder()
        .setId("metric-${UUID.randomUUID()}")
        .setMatchKind(matchKind)
        .setMatchValue(matchValue)
        .setPath(path)
        .setSuccess(success)
        .setLatencyMs(latencyMS.toLong())
        .setThroughputBps(throughputBPS.toLong())
        .build()

    private fun assertCachePath(
        config: RuntimeConfigResponse,
        kind: String,
        value: String,
        expectedType: PathType,
        expectedName: String,
    ) {
        val cache = config.decisionCacheList.singleOrNull {
            it.matchKind == kind && it.matchValue == value
        } ?: throw AssertionError(
            "cache for $kind $value not found in ${config.decisionCacheList}",
        )
        assertEquals(cache.toString(), expectedType, cache.selectedPath.type)
        assertEquals(cache.toString(), expectedName, cache.selectedPath.name)
    }

    private fun assertContainsPath(paths: List<PathRef>, expectedType: PathType, expectedName: String) {
        if (paths.any { it.type == expectedType && it.name == expectedName }) {
            return
        }
        throw AssertionError("path $expectedType/$expectedName not found in $paths")
    }

    private fun loadAsset(name: String): String {
        val context = InstrumentationRegistry.getInstrumentation().context
        return context.assets.open(name).bufferedReader().use { it.readText() }
    }

    private companion object {
        const val DEFAULT_CACHE_TTL_SECONDS = 604_800L

        val sampleConfig = """
            mixed-port: 7890
            allow-lan: false
            mode: rule
            log-level: info

            proxies:
              - name: demo-ss-1
                type: ss
                server: example-ss.invalid
                port: 8388
                cipher: aes-128-gcm
                password: fake-password
              - name: demo-vmess-1
                type: vmess
                server: example-vmess.invalid
                port: 443
                uuid: 00000000-0000-4000-8000-000000000000
                alterId: 0
                cipher: auto
                tls: true

            proxy-groups:
              - name: AUTO
                type: url-test
                proxies:
                  - demo-ss-1
                  - demo-vmess-1
                url: https://www.gstatic.com/generate_204
                interval: 300

            rules:
              - DOMAIN-SUFFIX,example.invalid,AUTO
              - MATCH,AUTO
        """.trimIndent()

        val realisticConfig = """
            mixed-port: 7890
            allow-lan: false
            mode: rule
            log-level: info

            proxies:
              - name: demo-reality
                type: vless
                server: reality.example.invalid
                port: 443
                uuid: 00000000-0000-4000-8000-000000000001
                network: tcp
                flow: xtls-rprx-vision
                tls: true
                servername: aws.amazon.com
                client-fingerprint: chrome
                packet-encoding: xudp
                reality-opts:
                  public-key: jNXHt1yRo0vDuchQlIP6Z0ZvjT3KtzVI-T4E7RoLJS0
                  short-id: 0123456789abcdef
              - name: demo-anytls
                type: anytls
                server: anytls.example.invalid
                port: 8443
                password: fake-anytls-password
                sni: tls.example.invalid
                idle-session-check-interval: 30
                idle-session-timeout: 30
                skip-cert-verify: true
              - name: demo-hysteria2
                type: hysteria2
                server: hy2.example.invalid
                port: 8444
                password: fake-hysteria2-password
                up: 200 Mbps
                down: 200 Mbps
                obfs: salamander
                obfs-password: fake-obfs-password
                sni: tls.example.invalid
                skip-cert-verify: true

            proxy-groups:
              - name: Proxy
                type: select
                proxies:
                  - demo-reality
                  - demo-anytls
                  - demo-hysteria2
              - name: Final
                type: select
                proxies:
                  - Proxy
                  - DIRECT

            rule-providers:
              cn-domain:
                type: http
                behavior: domain
                format: mrs
                url: https://raw.githubusercontent.com/MetaCubeX/meta-rules-dat/meta/geo/geosite/cn.mrs
                path: ./ruleset/meta-cn-domain.mrs
                interval: 86400
                proxy: Proxy
              private-ip:
                type: http
                behavior: ipcidr
                format: mrs
                url: https://raw.githubusercontent.com/MetaCubeX/meta-rules-dat/meta/geo/geoip/private.mrs
                path: ./ruleset/meta-private-ip.mrs
                interval: 86400
                proxy: Proxy

            rules:
              - RULE-SET,private-ip,DIRECT,no-resolve
              - RULE-SET,cn-domain,DIRECT
              - GEOSITE,openai,Proxy
              - GEOIP,CN,DIRECT
              - MATCH,Final
        """.trimIndent()
    }
}
