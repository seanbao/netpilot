package app.netpilot.android

import app.netpilot.contract.v1.*
import java.io.File
import org.junit.Assert.*
import org.junit.Assume.assumeTrue
import org.junit.Test

/** Codec controls only: synthetic PB rows cannot mint source, quota or actors. */
class AndroidEnhancementProxySetupPriorValidationTest {
    private val hash = "sha256:" + "a".repeat(64)
    private val now = 1_800_000_000_000L
    private val branch = "actual-native-branch"
    private val target = RuntimeTargetIdentity.newBuilder().setKind("domain").setValue("example.com")
        .setPort(443).setProtocol("tcp").setFamily("any").build()

    private fun source() = RuntimeEnhancementTargetCacheSource.newBuilder().setConfigurationRevision(hash)
        .setCatalogIdentitySha256(hash).setRecordSha256(hash).setScopeSha256(hash).setRuleSpace("actual-main")
        .setRuleFingerprint("actual-rule").setOriginalAdapter("Original").setNetworkContextId("actual-network")
        .setDnsContextId("actual-dns").setPublication(RuntimeEnhancementTargetCachePublication.newBuilder()
            .setOwnerEpoch("actual-owner").setArtifactSha256(hash).setNativeEpoch(1)
            .setRuleRevision("actual-rules").setProxyRevision("actual-proxies"))

    private fun path(candidate: String = branch, level: String = "bidirectional") =
        RuntimeEnhancementTargetCachePathSummary.newBuilder().setIdentityKind("scoped_branch").setCandidateIdentity(candidate)
            .setPath(RuntimeTargetPath.newBuilder().setType("node").setName("opaque-key-$candidate").setGraphGeneration(1))
            .setLevel(level).setRetainedEventCount(3).setSummary(RuntimeTargetLayerSummary.newBuilder().setState("available")
                .setSuccessCount(3).setConfidenceBps(8500).setLastObservedUnixMs(now - 10).setValidUntilUnixMs(now + 1000))

    private fun prior(candidate: String = branch) = RuntimeEnhancementProxySetupPrior.newBuilder()
        .setIdentityKind("scoped_branch").setCandidateIdentity(candidate).setProtocol("socks5_connect")
        .setRequestedAddress("example.com:443").setSampleCount(3).setWaitingP50Ms(42)
        .setFirstObservedUnixMs(now - 30).setLastObservedUnixMs(now - 10).setValidUntilUnixMs(now + 1000)
        .setState("waiting_prior_current").setSourceCurrent(true).setPermissionCurrent(true).setEligibleForRank(true)

    private fun entry() = RuntimeEnhancementTargetCacheEntry.newBuilder().setId(hash).setRecordId("egr1:" + "a".repeat(32))
        .setTarget(target).setObservedAtUnixMs(now - 10).setValidUntilUnixMs(now + 300000).setSource(source())
        .addPaths(path()).addSetupPriors(prior())

    private fun validate(entries: List<RuntimeEnhancementTargetCacheEntry>, selected: RuntimeTargetIdentity? = null,
        continuation: Boolean = false, capture: Long = now) {
        val command = ReadRuntimeEnhancementTargetCacheRequest.newBuilder()
        if (continuation) command.setPageToken("recpc1_" + "B".repeat(32)) else {
            val first = RuntimeEnhancementTargetCachePageFirst.newBuilder().setProfileId("profile").setPageSize(8)
            if (selected != null) first.setTarget(selected).setPageSize(2)
            command.setFirst(first)
        }
        val page = ReadRuntimeEnhancementTargetCacheResponse.newBuilder().setProfileId("profile")
            .setSourceStateVersion(StateVersion.newBuilder().setLineage("s1:" + "a".repeat(32)).setGeneration(2))
            .setCacheRevision(hash).setReadRevision(hash).setSnapshotId("recps1_" + "A".repeat(32))
            .setSnapshotUnixMs(capture).setComplete(true).setOffset(if (continuation) 1 else 0)
            .setTotalEntries(entries.size + if (continuation) 1 else 0).setNextOffset(entries.size + if (continuation) 1 else 0)
            .addAllEntries(entries)
        if (selected != null) page.setSelectedTarget(selected)
        AndroidEnhancementTargetCacheValidation.result(ExecuteRequest.newBuilder().setReadRuntimeEnhancementTargetCache(command).build(),
            ExecuteResponse.newBuilder().setReadRuntimeEnhancementTargetCache(page).build())
    }

    private fun valid(value: RuntimeEnhancementTargetCacheEntry.Builder) = validate(listOf(value.build()))
    private fun reject(value: RuntimeEnhancementTargetCacheEntry.Builder) =
        assertThrows(AndroidControlV1ProviderDataException::class.java) { valid(value) }

    @Test fun `eligible waiting is captured proxy command prior not target latency or new authority`() {
        val value = entry().build()
        validate(listOf(value))
        validate(listOf(value), target, continuation = true)
        assertEquals(42, value.setupPriorsList.single().waitingP50Ms)
        assertEquals(0, value.pathsList.single().summary.latencyP50Ms)
        assertEquals("bidirectional", value.pathsList.single().level)
        // Validation neither changes summaries nor renews the captured clock.
        assertEquals(now + 1000, value.setupPriorsList.single().validUntilUnixMs)
        assertFalse(value.hasTransfer())
    }

    @Test fun `observed ACK and unknown source stay distinct from false and eligible`() {
        val insufficient = prior().setSampleCount(1).setState("observed_only").setEligibleForRank(false)
        valid(entry().clearPaths().addPaths(path(level = "dial").setSummary(RuntimeTargetLayerSummary.newBuilder().setState("unconfirmed")))
            .setSetupPriors(0, insufficient))
        val unknown = prior().setState("observed_only").clearSourceCurrent().clearPermissionCurrent().clearEligibleForRank().build()
        valid(entry().setSetupPriors(0, unknown))
        assertFalse(unknown.hasSourceCurrent())
        assertFalse(unknown.hasPermissionCurrent())
        assertFalse(unknown.hasEligibleForRank())
        valid(entry().setSetupPriors(0, prior().setState("observed_only").setEligibleForRank(false)))
        reject(entry().setSetupPriors(0, insufficient.clearEligibleForRank()))
        reject(entry().setSetupPriors(0, prior().setState("observed_only").clearEligibleForRank()))
        reject(entry().setSetupPriors(0, unknown.toBuilder().setEligibleForRank(true)))
    }

    @Test fun `history preserves original deadline on expiry and explicit source or permission revoke`() {
        valid(entry().setSetupPriors(0, prior().setState("historical").setValidUntilUnixMs(now).setEligibleForRank(false)))
        for (revoked in listOf(prior().setState("historical").setSourceCurrent(false).setEligibleForRank(false),
            prior().setState("historical").setPermissionCurrent(false).setEligibleForRank(false))) {
            valid(entry().setSetupPriors(0, revoked))
            assertEquals(now + 1000, revoked.validUntilUnixMs)
            reject(entry().setSetupPriors(0, revoked.clone().clearEligibleForRank()))
            reject(entry().setSetupPriors(0, revoked.clone().setEligibleForRank(true)))
        }
        reject(entry().setSetupPriors(0, prior().setState("historical").setEligibleForRank(false)))
        reject(entry().setSetupPriors(0, prior().setValidUntilUnixMs(now)))
        reject(entry().setSetupPriors(0, prior().setState("observed_only").setSourceCurrent(false).setEligibleForRank(false)))
    }

    @Test fun `v1 wire rejects future historical setup with unknown source and permission`() {
        // Inert Core read-model shape: unknown facets cannot support a known
        // historical label. This DTO is never source or allocation authority.
        val unknown = prior().setState("historical").clearSourceCurrent().clearPermissionCurrent()
            .setEligibleForRank(false).build()
        val wire = RuntimeEnhancementTargetCacheEntry.parseFrom(entry().setSetupPriors(0, unknown).build().toByteArray())
        val observed = wire.setupPriorsList.single()
        assertFalse(observed.hasSourceCurrent())
        assertFalse(observed.hasPermissionCurrent())
        assertTrue(observed.hasEligibleForRank())
        assertFalse(observed.eligibleForRank)
        assertEquals(now + 1000, observed.validUntilUnixMs)
        assertArrayEquals(unknown.toByteArray(), observed.toByteArray())
        assertThrows(AndroidControlV1ProviderDataException::class.java) { validate(listOf(wire)) }
    }

    @Test fun `v1 wire accepts future observed only setup with unknown source and permission`() {
        val unknown = prior().setState("observed_only").clearSourceCurrent().clearPermissionCurrent()
            .setEligibleForRank(false).build()
        val wire = RuntimeEnhancementTargetCacheEntry.parseFrom(entry().setSetupPriors(0, unknown).build().toByteArray())
        val observed = wire.setupPriorsList.single()
        assertFalse(observed.hasSourceCurrent())
        assertFalse(observed.hasPermissionCurrent())
        assertTrue(observed.hasEligibleForRank())
        assertFalse(observed.eligibleForRank)
        assertEquals(now + 1000, observed.validUntilUnixMs)
        assertArrayEquals(unknown.toByteArray(), observed.toByteArray())
        validate(listOf(wire))
    }

    @Test fun `v1 wire accepts expired historical setup with unknown source and permission`() {
        val unknown = prior().setState("historical").setValidUntilUnixMs(now)
            .clearSourceCurrent().clearPermissionCurrent().setEligibleForRank(false).build()
        val wire = RuntimeEnhancementTargetCacheEntry.parseFrom(entry().setSetupPriors(0, unknown).build().toByteArray())
        val observed = wire.setupPriorsList.single()
        assertFalse(observed.hasSourceCurrent())
        assertFalse(observed.hasPermissionCurrent())
        assertTrue(observed.hasEligibleForRank())
        assertFalse(observed.eligibleForRank)
        assertEquals(now, observed.validUntilUnixMs)
        assertArrayEquals(unknown.toByteArray(), observed.toByteArray())
        validate(listOf(wire))
    }

    @Test fun `eligible requires all present true flags and three real setup samples`() {
        for (bad in listOf(prior().clearSourceCurrent(), prior().clearPermissionCurrent(), prior().clearEligibleForRank(),
            prior().setSourceCurrent(false), prior().setPermissionCurrent(false), prior().setEligibleForRank(false),
            prior().setSampleCount(2))) reject(entry().setSetupPriors(0, bad))
    }

    @Test fun `only same candidate current bidirectional available three can support eligibility`() {
        val original = path()
        val badRows = listOf(path(level = "dial"), path(level = "tls"), path(level = "http"),
            path().setSummary(original.summary.toBuilder().setState("unconfirmed")),
            path().setSummary(original.summary.toBuilder().setState("degraded")),
            path().setSummary(original.summary.toBuilder().setSuccessCount(2)),
            path().setSummary(original.summary.toBuilder().setValidUntilUnixMs(now)),
            path().setSummary(original.summary.toBuilder().setLastObservedUnixMs(0)),
            path().setSummary(original.summary.toBuilder().setCooldownUntilUnixMs(now + 1)))
        badRows.forEach { reject(entry().clearPaths().addPaths(it)) }
        reject(entry().clearPaths().addPaths(path(branch, "dial")).addPaths(path("other-branch")))
    }

    @Test fun `same IP target or profile cannot borrow another record scopes healthy candidate`() {
        val ip = target.toBuilder().setKind("ipv4").setValue("8.8.8.8").setFamily("ipv4").build()
        val healthy = entry().setTarget(ip).setSetupPriors(0, prior().setRequestedAddress("8.8.8.8:443")).build()
        val foreign = entry().setId("sha256:" + "b".repeat(64)).setRecordId("egr1:" + "b".repeat(32))
            .setTarget(ip).setSource(source().setScopeSha256("sha256:" + "b".repeat(64)))
            .clearPaths().addPaths(path(level = "dial"))
            .setSetupPriors(0, prior().setRequestedAddress("8.8.8.8:443")).build()
        assertThrows(AndroidControlV1ProviderDataException::class.java) { validate(listOf(healthy, foreign)) }
    }

    @Test fun `same candidate cannot borrow a different actual path name or native generation`() {
        val dial = path(level = "dial")
        val bidi = path()
        valid(entry().clearPaths().addPaths(dial).addPaths(bidi))
        reject(entry().clearPaths().addPaths(dial).addPaths(bidi.clone()
            .setPath(bidi.path.toBuilder().setName("different-native-path"))))
        reject(entry().clearPaths().addPaths(dial).addPaths(bidi.clone()
            .setPath(bidi.path.toBuilder().setGraphGeneration(2))))
    }

    @Test fun `prior identities kinds direct candidates and protocols cannot substitute actor roles`() {
        for (bad in listOf(prior().setIdentityKind("node"), prior().setCandidateIdentity("unknown"),
            prior().setProtocol("tcp_connect"), prior().setProtocol("tls"), prior().setProtocol("http"), prior().setState("target_available"))) {
            reject(entry().setSetupPriors(0, bad))
        }
        reject(entry().setTarget(target.toBuilder().setProtocol("udp")))
        reject(entry().setPaths(0, path().setPath(RuntimeTargetPath.newBuilder().setType("direct").setGraphGeneration(1))))
        valid(entry().setSetupPriors(0, prior().setProtocol("http_connect")))
    }

    @Test fun `maximum eight priors are strongly candidate unique even with other protocol or address`() {
        val maximum = entry().clearPaths().clearSetupPriors()
        for (index in 0..7) maximum.addPaths(path("branch-$index")).addSetupPriors(prior("branch-$index"))
        valid(maximum)
        reject(maximum.clone().addSetupPriors(prior("branch-0").setProtocol("http_connect")))
        reject(entry().addSetupPriors(prior().setRequestedAddress("8.8.8.8:443")))
    }

    @Test fun `safe counts durations and original observation interval cannot be rebased`() {
        for (bad in listOf(prior().setSampleCount(0), prior().setSampleCount(17), prior().setSampleCount(-1),
            prior().setWaitingP50Ms(0), prior().setWaitingP50Ms(120001), prior().setWaitingP50Ms(-1),
            prior().setFirstObservedUnixMs(0), prior().setFirstObservedUnixMs(now), prior().setLastObservedUnixMs(now + 1),
            prior().setValidUntilUnixMs(now - 10), prior().setValidUntilUnixMs(8_640_000_000_000_001L))) {
            reject(entry().setSetupPriors(0, bad))
        }
        valid(entry().setSetupPriors(0, prior().setSampleCount(16).setWaitingP50Ms(120000)))
    }

    @Test fun `strict host port address matches exact target but never resolves or widens scope`() {
        valid(entry().setSetupPriors(0, prior().setRequestedAddress("EXAMPLE.COM.:443")))
        valid(entry().setSetupPriors(0, prior().setRequestedAddress("8.8.8.8:443")))
        valid(entry().setSetupPriors(0, prior().setRequestedAddress("[2001:4860:4860::8888]:443")))
        for (address in listOf("example.com", "example.com:0", "example.com:65536", "example.com:8443", "example.com:443x",
            "https://example.com:443", "user@example.com:443", "example.com:443/path", " example.com:443", "example.com:443 ",
            "example.com\u0000:443", "example.com..:443", "other.example:443", "2001:4860:4860::8888:443",
            "[2001:4860:4860::8888%wlan0]:443", "0.1.2.3:443", "127.0.0.1:443", "10.1.2.3:443", "[::1]:443", "[fc00::1]:443",
            "x".repeat(321) + ":443")) reject(entry().setSetupPriors(0, prior().setRequestedAddress(address)))
        val ipv4 = target.toBuilder().setKind("ipv4").setValue("8.8.8.8").setFamily("ipv4")
        valid(entry().setTarget(ipv4).setSetupPriors(0, prior().setRequestedAddress("8.8.8.8:443")))
        reject(entry().setTarget(ipv4).setSetupPriors(0, prior().setRequestedAddress("8.8.4.4:443")))
        reject(entry().setTarget(ipv4).setSetupPriors(0, prior().setRequestedAddress("example.com:443")))
        val ipv6 = target.toBuilder().setKind("ipv6").setValue("2001:4860:4860::8888").setFamily("ipv6")
        valid(entry().setTarget(ipv6).setSetupPriors(0, prior().setRequestedAddress("[2001:4860:4860:0:0:0:0:8888]:443")))
        reject(entry().setTarget(ipv6).setSetupPriors(0, prior().setRequestedAddress("[2001:4860:4860::8844]:443")))
    }

    @Test fun `entry source remains required even when all displayed prior flags claim current`() {
        reject(entry().clearSource())
        reject(entry().setSource(source().clearPublication()))
        reject(entry().setSource(source().setScopeSha256("unknown")))
    }

    @Test fun `actual current native producer PB is consumed without header changes or fresh allocation`() {
        val directory = System.getenv("NETPILOT_PROXY_SETUP_FIXTURE_DIR")
        // An ordinary suite without this explicit producer artifact does not
        // claim actual Native coverage. Root's evidence gate supplies it.
        assumeTrue("current actual Native producer artifact must be supplied", directory != null)
        val request = RequestEnvelope.parseFrom(File(directory!!, "proxy-setup-current.request.pb").readBytes())
        val response = ResponseEnvelope.parseFrom(File(directory, "proxy-setup-current.response.pb").readBytes())
        assertEquals(1, request.protocolVersion)
        assertEquals(1, response.protocolVersion)
        assertEquals(SchemaMetadata.SCHEMA_FINGERPRINT, request.schemaFingerprint)
        assertEquals(SchemaMetadata.SCHEMA_FINGERPRINT, response.schemaFingerprint)
        assertEquals(request.requestId, response.requestId)
        assertTrue(request.hasExecute())
        assertTrue(response.hasExecute())
        assertTrue(request.execute.hasReadRuntimeEnhancementTargetCache())
        assertTrue(response.execute.hasReadRuntimeEnhancementTargetCache())
        // Captured snapshot validation intentionally does not consult NOW or
        // execute the archived request against JNI after its deadline.
        AndroidEnhancementTargetCacheValidation.request(request.execute)
        AndroidEnhancementTargetCacheValidation.result(request.execute, response.execute)
        val page = response.execute.readRuntimeEnhancementTargetCache
        assertEquals(1, page.entriesCount)
        val actual = page.entriesList.single()
        assertEquals(1, actual.setupPriorsCount)
        val waiting = actual.setupPriorsList.single()
        assertEquals("waiting_prior_current", waiting.state)
        assertEquals("socks5_connect", waiting.protocol)
        assertEquals(3, waiting.sampleCount)
        assertTrue(waiting.hasSourceCurrent() && waiting.sourceCurrent)
        assertTrue(waiting.hasPermissionCurrent() && waiting.permissionCurrent)
        assertTrue(waiting.hasEligibleForRank() && waiting.eligibleForRank)
        assertTrue(actual.pathsList.any { it.candidateIdentity == waiting.candidateIdentity && it.level == "bidirectional" &&
            it.summary.state == "available" && it.summary.successCount >= 3 && it.summary.validUntilUnixMs > page.snapshotUnixMs })
        assertTrue(actual.pathsList.filter { it.candidateIdentity == waiting.candidateIdentity && it.level == "dial" }
            .all { it.summary.successCount == 0 && it.summary.latencyP50Ms == 0 })
    }
}
