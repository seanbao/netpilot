package app.netpilot.android

import app.netpilot.contract.v1.*
import java.io.File
import org.junit.Assert.*
import org.junit.Assume.assumeTrue
import org.junit.Test

/** Captured codec controls only, not actor/RTT/protocol/application evidence. */
class AndroidEnhancementResponseStartPriorValidationTest {
    private val hash = "sha256:" + "a".repeat(64)
    private val now = 1_800_000_000_000L
    private val branch = "actual-response-branch"
    private val target = RuntimeTargetIdentity.newBuilder().setKind("domain").setValue("example.com")
        .setPort(443).setProtocol("tcp").setFamily("any").build()

    private fun source() = RuntimeEnhancementTargetCacheSource.newBuilder().setConfigurationRevision(hash)
        .setCatalogIdentitySha256(hash).setRecordSha256(hash).setScopeSha256(hash).setRuleSpace("actual-main")
        .setRuleFingerprint("actual-rule").setOriginalAdapter("Original").setNetworkContextId("actual-network")
        .setDnsContextId("actual-dns").setPublication(RuntimeEnhancementTargetCachePublication.newBuilder()
            .setOwnerEpoch("actual-owner").setArtifactSha256(hash).setNativeEpoch(1)
            .setRuleRevision("actual-rules").setProxyRevision("actual-proxies"))

    private fun path(candidate: String = branch, level: String = "bidirectional", direct: Boolean = false) =
        RuntimeEnhancementTargetCachePathSummary.newBuilder().setIdentityKind("scoped_branch").setCandidateIdentity(candidate)
            .setPath(RuntimeTargetPath.newBuilder().setType(if (direct) "direct" else "node")
                .setName(if (direct) "" else "opaque-$candidate").setGraphGeneration(1))
            .setLevel(level).setRetainedEventCount(3).setSummary(RuntimeTargetLayerSummary.newBuilder().setState("available")
                .setSuccessCount(3).setConfidenceBps(8500).setLastObservedUnixMs(now - 10).setValidUntilUnixMs(now + 1000))

    private fun prior(candidate: String = branch) = RuntimeEnhancementResponseStartPrior.newBuilder()
        .setIdentityKind("scoped_branch").setCandidateIdentity(candidate).setMeasurementKind("dial_to_first_down")
        .setSampleCount(3).setWaitingP50Ms(73).setFirstObservedUnixMs(now - 30).setLastObservedUnixMs(now - 10)
        .setValidUntilUnixMs(now + 1000).setState("waiting_prior_current")
        .setSourceCurrent(true).setPermissionCurrent(true).setEligibleForRank(true)

    private fun entry() = RuntimeEnhancementTargetCacheEntry.newBuilder().setId(hash).setRecordId("egr1:" + "a".repeat(32))
        .setTarget(target).setObservedAtUnixMs(now - 10).setValidUntilUnixMs(now + 300000).setSource(source())
        .addPaths(path()).addResponseStartPriors(prior())

    private fun validate(entries: List<RuntimeEnhancementTargetCacheEntry>, continuation: Boolean = false) {
        val command = ReadRuntimeEnhancementTargetCacheRequest.newBuilder()
        if (continuation) command.setPageToken("recpc1_" + "B".repeat(32)) else command.setFirst(
            RuntimeEnhancementTargetCachePageFirst.newBuilder().setProfileId("profile").setPageSize(8))
        val page = ReadRuntimeEnhancementTargetCacheResponse.newBuilder().setProfileId("profile")
            .setSourceStateVersion(StateVersion.newBuilder().setLineage("s1:" + "a".repeat(32)).setGeneration(2))
            .setCacheRevision(hash).setReadRevision(hash).setSnapshotId("recps1_" + "A".repeat(32))
            .setSnapshotUnixMs(now).setComplete(true).setOffset(if (continuation) 1 else 0)
            .setTotalEntries(entries.size + if (continuation) 1 else 0).setNextOffset(entries.size + if (continuation) 1 else 0)
            .addAllEntries(entries)
        AndroidEnhancementTargetCacheValidation.result(ExecuteRequest.newBuilder().setReadRuntimeEnhancementTargetCache(command).build(),
            ExecuteResponse.newBuilder().setReadRuntimeEnhancementTargetCache(page).build())
    }

    private fun valid(value: RuntimeEnhancementTargetCacheEntry.Builder) = validate(listOf(value.build()))
    private fun reject(value: RuntimeEnhancementTargetCacheEntry.Builder) =
        assertThrows(AndroidControlV1ProviderDataException::class.java) { valid(value) }

    @Test fun `independent response start accepts DIRECT and proxy without changing target summaries`() {
        for (direct in listOf(false, true)) {
            val value = entry().setPaths(0, path(direct = direct)).build()
            validate(listOf(value))
            validate(listOf(value), continuation = true)
            assertEquals(73, value.responseStartPriorsList.single().waitingP50Ms)
            assertEquals(0, value.pathsList.single().summary.latencyP50Ms)
            assertEquals("bidirectional", value.pathsList.single().level)
            assertEquals(now + 1000, value.responseStartPriorsList.single().validUntilUnixMs)
            assertEquals(0, value.setupPriorsCount)
        }
    }

    @Test fun `unknown is absent not false and observation never invents eligibility`() {
        val unknown = prior().setState("observed_only").clearSourceCurrent().clearPermissionCurrent().clearEligibleForRank().build()
        valid(entry().setResponseStartPriors(0, unknown))
        assertFalse(unknown.hasSourceCurrent())
        assertFalse(unknown.hasPermissionCurrent())
        assertFalse(unknown.hasEligibleForRank())
        valid(entry().setResponseStartPriors(0, prior().setState("observed_only").setEligibleForRank(false)))
        val insufficient = prior().setSampleCount(1).setState("observed_only").setEligibleForRank(false)
        valid(entry().setResponseStartPriors(0, insufficient))
        reject(entry().setResponseStartPriors(0, insufficient.clearEligibleForRank()))
        reject(entry().setResponseStartPriors(0, unknown.toBuilder().setEligibleForRank(true)))
        reject(entry().setResponseStartPriors(0, prior().setState("observed_only").clearEligibleForRank()))
    }

    @Test fun `historical expiry or own source and permission revoke do not rewrite original deadline`() {
        valid(entry().setResponseStartPriors(0, prior().setState("historical").setValidUntilUnixMs(now).setEligibleForRank(false)))
        for (historical in listOf(prior().setState("historical").setSourceCurrent(false).setEligibleForRank(false),
            prior().setState("historical").setPermissionCurrent(false).setEligibleForRank(false))) {
            valid(entry().setResponseStartPriors(0, historical))
            assertEquals(now + 1000, historical.validUntilUnixMs)
            reject(entry().setResponseStartPriors(0, historical.clone().clearEligibleForRank()))
            reject(entry().setResponseStartPriors(0, historical.clone().setEligibleForRank(true)))
        }
        reject(entry().setResponseStartPriors(0, prior().setState("historical").setEligibleForRank(false)))
        reject(entry().setResponseStartPriors(0, prior().setValidUntilUnixMs(now)))
        reject(entry().setResponseStartPriors(0, prior().setState("observed_only").setSourceCurrent(false).setEligibleForRank(false)))
    }

    @Test fun `v1 wire rejects future historical response start with unknown source and permission`() {
        // Inert Core read-model shape only; serialized priors cannot mint
        // a native receipt, lease, positive Current or execution authority.
        val unknown = prior().setState("historical").clearSourceCurrent().clearPermissionCurrent()
            .setEligibleForRank(false).build()
        val wire = RuntimeEnhancementTargetCacheEntry.parseFrom(entry().setResponseStartPriors(0, unknown).build().toByteArray())
        val observed = wire.responseStartPriorsList.single()
        assertFalse(observed.hasSourceCurrent())
        assertFalse(observed.hasPermissionCurrent())
        assertTrue(observed.hasEligibleForRank())
        assertFalse(observed.eligibleForRank)
        assertEquals(now + 1000, observed.validUntilUnixMs)
        assertArrayEquals(unknown.toByteArray(), observed.toByteArray())
        assertThrows(AndroidControlV1ProviderDataException::class.java) { validate(listOf(wire)) }
    }

    @Test fun `v1 wire accepts future observed only response start with unknown source and permission`() {
        val unknown = prior().setState("observed_only").clearSourceCurrent().clearPermissionCurrent()
            .setEligibleForRank(false).build()
        val wire = RuntimeEnhancementTargetCacheEntry.parseFrom(entry().setResponseStartPriors(0, unknown).build().toByteArray())
        val observed = wire.responseStartPriorsList.single()
        assertFalse(observed.hasSourceCurrent())
        assertFalse(observed.hasPermissionCurrent())
        assertTrue(observed.hasEligibleForRank())
        assertFalse(observed.eligibleForRank)
        assertEquals(now + 1000, observed.validUntilUnixMs)
        assertArrayEquals(unknown.toByteArray(), observed.toByteArray())
        validate(listOf(wire))
    }

    @Test fun `v1 wire accepts expired historical response start with unknown source and permission`() {
        val unknown = prior().setState("historical").setValidUntilUnixMs(now)
            .clearSourceCurrent().clearPermissionCurrent().setEligibleForRank(false).build()
        val wire = RuntimeEnhancementTargetCacheEntry.parseFrom(entry().setResponseStartPriors(0, unknown).build().toByteArray())
        val observed = wire.responseStartPriorsList.single()
        assertFalse(observed.hasSourceCurrent())
        assertFalse(observed.hasPermissionCurrent())
        assertTrue(observed.hasEligibleForRank())
        assertFalse(observed.eligibleForRank)
        assertEquals(now, observed.validUntilUnixMs)
        assertArrayEquals(unknown.toByteArray(), observed.toByteArray())
        validate(listOf(wire))
    }

    @Test fun `candidate own chain false may narrow overall publication true or unknown`() {
        for (overall in listOf<Boolean?>(true, null)) {
            val current = RuntimeEnhancementTargetTransferCurrent.newBuilder().setObservedAtUnixMs(now).setPermissionCurrent(true)
            if (overall != null) current.setSourceCurrent(overall)
            val adoption = RuntimeEnhancementTargetTransferAdoption.newBuilder().setAttemptId("original-return").setStage("adapter_return")
                .setCandidateIdentity(branch).setObservedAtUnixMs(now - 10).setSelection(RuntimeEnhancementTargetSelectionFacts.newBuilder()
                    .setRankBasis("original_rule_preferred").setActualAttemptLane("rank_selected").setSelectedCandidateIdentity(branch))
            val transfer = RuntimeEnhancementTargetTransferEvidence.newBuilder().setState("no_qualified_samples").setHistoricalOnly(true)
                .setCreatedAtUnixMs(now - 10).setValidUntilUnixMs(now + 1000).addAdoptions(adoption).setCurrent(current)
            valid(entry().setTransfer(transfer).setResponseStartPriors(0,
                prior().setState("historical").setSourceCurrent(false).setEligibleForRank(false)))
        }
    }

    @Test fun `current needs every present true flag and three distinct observations`() {
        for (bad in listOf(prior().clearSourceCurrent(), prior().clearPermissionCurrent(), prior().clearEligibleForRank(),
            prior().setSourceCurrent(false), prior().setPermissionCurrent(false), prior().setEligibleForRank(false), prior().setSampleCount(2))) {
            reject(entry().setResponseStartPriors(0, bad))
        }
    }

    @Test fun `setup ACK dial TLS HTTP or another candidate cannot lend response availability`() {
        val original = path()
        for (bad in listOf(path(level = "dial"), path(level = "tls"), path(level = "http"),
            path().setSummary(original.summary.toBuilder().setState("unconfirmed")),
            path().setSummary(original.summary.toBuilder().setState("cooling")),
            path().setSummary(original.summary.toBuilder().setSuccessCount(2)),
            path().setSummary(original.summary.toBuilder().setValidUntilUnixMs(now)),
            path().setSummary(original.summary.toBuilder().setCooldownUntilUnixMs(now + 1)))) {
            reject(entry().clearPaths().addPaths(bad))
        }
        reject(entry().clearPaths().addPaths(path(branch, "dial")).addPaths(path("other-branch")))
        val ack = RuntimeEnhancementProxySetupPrior.newBuilder().setIdentityKind("scoped_branch").setCandidateIdentity(branch)
            .setProtocol("socks5_connect").setRequestedAddress("example.com:443").setSampleCount(3).setWaitingP50Ms(42)
            .setFirstObservedUnixMs(now - 30).setLastObservedUnixMs(now - 10).setValidUntilUnixMs(now + 1000)
            .setState("waiting_prior_current").setSourceCurrent(true).setPermissionCurrent(true).setEligibleForRank(true)
        reject(entry().addSetupPriors(ack).setResponseStartPriors(0, prior().setSampleCount(2)))
    }

    @Test fun `same IP scope and source entry cannot lend another records bidi layer`() {
        val ip = target.toBuilder().setKind("ipv4").setValue("8.8.8.8").setFamily("ipv4").build()
        val healthy = entry().setTarget(ip).build()
        val foreign = entry().setId("sha256:" + "b".repeat(64)).setRecordId("egr1:" + "b".repeat(32))
            .setSource(source().setScopeSha256("sha256:" + "b".repeat(64))).setTarget(ip).clearPaths().addPaths(path(level = "dial")).build()
        assertThrows(AndroidControlV1ProviderDataException::class.java) { validate(listOf(healthy, foreign)) }
    }

    @Test fun `same candidate joins exact path type name and native generation`() {
        val dial = path(level = "dial")
        val bidi = path()
        valid(entry().clearPaths().addPaths(dial).addPaths(bidi))
        for (changed in listOf(bidi.path.toBuilder().setName("another-native-path"), bidi.path.toBuilder().setGraphGeneration(2),
            bidi.path.toBuilder().setType("proxy_group"))) {
            reject(entry().clearPaths().addPaths(dial).addPaths(bidi.clone().setPath(changed)))
        }
    }

    @Test fun `measurements identity and protocol cannot be relabeled as proxy ACK or RTT`() {
        for (bad in listOf(prior().setIdentityKind("node"), prior().setCandidateIdentity("unknown"),
            prior().setMeasurementKind("socks5_connect"), prior().setMeasurementKind("http_connect"), prior().setMeasurementKind("rtt"),
            prior().setState("tcp_connected"))) reject(entry().setResponseStartPriors(0, bad))
        reject(entry().setTarget(target.toBuilder().setProtocol("udp")))
        reject(entry().clearSource())
    }

    @Test fun `eight unique candidates and sixteen bounded samples retain original capture times`() {
        val maximum = entry().clearPaths().clearResponseStartPriors()
        for (index in 0..7) maximum.addPaths(path("branch-$index")).addResponseStartPriors(prior("branch-$index"))
        valid(maximum)
        reject(maximum.clone().addResponseStartPriors(prior("branch-0")))
        for (bad in listOf(prior().setSampleCount(0), prior().setSampleCount(17), prior().setSampleCount(-1), prior().setWaitingP50Ms(0),
            prior().setWaitingP50Ms(120001), prior().setWaitingP50Ms(-1), prior().setFirstObservedUnixMs(0),
            prior().setFirstObservedUnixMs(now), prior().setLastObservedUnixMs(now + 1), prior().setValidUntilUnixMs(now - 10),
            prior().setValidUntilUnixMs(8_640_000_000_000_001L))) reject(entry().setResponseStartPriors(0, bad))
        valid(entry().setResponseStartPriors(0, prior().setSampleCount(16).setWaitingP50Ms(120000)))
    }

    @Test fun `actual response start current PB retains original source headers and captured interval`() {
        val directory = System.getenv("NETPILOT_RESPONSE_START_FIXTURE_DIR")
        // No artifact means no actual-producer coverage claim. The dedicated
        // Root gate supplies this env and must observe the case NOT skipped.
        assumeTrue("actual current response-start producer artifact must be supplied", directory != null)
        val request = RequestEnvelope.parseFrom(File(directory!!, "response-start-current.request.pb").readBytes())
        val response = ResponseEnvelope.parseFrom(File(directory, "response-start-current.response.pb").readBytes())
        assertEquals(1, request.protocolVersion)
        assertEquals(1, response.protocolVersion)
        assertEquals(SchemaMetadata.SCHEMA_FINGERPRINT, request.schemaFingerprint)
        assertEquals(SchemaMetadata.SCHEMA_FINGERPRINT, response.schemaFingerprint)
        assertEquals(request.requestId, response.requestId)
        assertTrue(request.hasExecute() && response.hasExecute())
        assertTrue(request.execute.hasReadRuntimeEnhancementTargetCache())
        assertTrue(response.execute.hasReadRuntimeEnhancementTargetCache())
        // Parse the frozen capture, never rewrite a schema header or replay an
        // expired request through JNI to manufacture current authority.
        AndroidEnhancementTargetCacheValidation.request(request.execute)
        AndroidEnhancementTargetCacheValidation.result(request.execute, response.execute)
        val page = response.execute.readRuntimeEnhancementTargetCache
        assertTrue(page.hasSourceStateVersion())
        assertTrue(response.completedUnixMs >= page.snapshotUnixMs)
        assertEquals(1, page.entriesCount)
        val actual = page.entriesList.single()
        assertTrue(actual.hasSource() && actual.source.hasPublication())
        assertTrue(actual.source.publication.nativeEpoch != 0L)
        assertEquals(1, actual.responseStartPriorsCount)
        val waiting = actual.responseStartPriorsList.single()
        assertEquals("scoped_branch", waiting.identityKind)
        assertEquals("dial_to_first_down", waiting.measurementKind)
        assertEquals("waiting_prior_current", waiting.state)
        assertEquals(3, waiting.sampleCount)
        assertTrue(waiting.waitingP50Ms in 1..120000)
        assertTrue(waiting.firstObservedUnixMs > 0 && waiting.lastObservedUnixMs >= waiting.firstObservedUnixMs)
        assertTrue(waiting.lastObservedUnixMs <= page.snapshotUnixMs && waiting.validUntilUnixMs > page.snapshotUnixMs)
        assertTrue(waiting.hasSourceCurrent() && waiting.sourceCurrent)
        assertTrue(waiting.hasPermissionCurrent() && waiting.permissionCurrent)
        assertTrue(waiting.hasEligibleForRank() && waiting.eligibleForRank)
        val sameCandidate = actual.pathsList.filter { it.candidateIdentity == waiting.candidateIdentity }
        assertTrue(sameCandidate.isNotEmpty())
        assertTrue(sameCandidate.all { it.path == sameCandidate.first().path && it.identityKind == "scoped_branch" })
        assertTrue(sameCandidate.any { it.level == "bidirectional" && it.summary.state == "available" &&
            it.summary.successCount >= 3 && it.summary.validUntilUnixMs > page.snapshotUnixMs })
        assertTrue(sameCandidate.filter { it.level == "dial" }.all { it.summary.successCount == 0 && it.summary.latencyP50Ms == 0 })
    }
}
