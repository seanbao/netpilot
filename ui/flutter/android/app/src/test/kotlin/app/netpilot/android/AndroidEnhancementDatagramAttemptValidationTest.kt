package app.netpilot.android

import app.netpilot.contract.v1.*
import java.io.File
import org.junit.Assume.assumeTrue
import org.junit.Assert.*
import org.junit.Test

/** Controlled DTO validation only, not Native custody, reachability or permission. */
class AndroidEnhancementDatagramAttemptValidationTest {
    @Test fun `actual original UDP4 and UDP6 whole receipts cross strict Host`() {
        val folder = System.getenv("NETPILOT_SCOPED_DATAGRAM_RECEIPT_DIR")
        assumeTrue("actual current UDP receipt producer artifact must be supplied", !folder.isNullOrEmpty())
        for ((family, peer) in listOf("udp4" to "198.51.100.10", "udp6" to "2001:db8::10")) {
            val q = RequestEnvelope.parseFrom(File(folder, "$family.request.pb").readBytes())
            val r = ResponseEnvelope.parseFrom(File(folder, "$family.response.pb").readBytes())
            assertEquals(SchemaMetadata.SCHEMA_FINGERPRINT, q.schemaFingerprint)
            assertEquals(q.schemaFingerprint, r.schemaFingerprint)
            assertEquals(q.requestId, r.requestId)
            assertFalse(r.hasError())
            AndroidEnhancementTargetCacheValidation.request(q.execute)
            AndroidEnhancementTargetCacheValidation.result(q.execute, r.execute)
            val entry = r.execute.readRuntimeEnhancementTargetCache.entriesList.single()
            val fact = entry.datagramAttemptsList.single()
            assertEquals(peer, fact.peerIp)
            assertEquals(80, fact.peerPort)
            assertEquals(36L, fact.sentBytes)
            assertEquals(38L, fact.receivedBytes)
            assertEquals("matched_bidirectional", fact.stage)
            assertEquals("udp", entry.target.protocol)
            assertFalse(entry.hasTransfer())
        }
    }
    private val hash = "sha256:" + "a".repeat(64)
    private val now = 1_800_000_000_000L
    private val branch = "captured-datagram-branch"
    private val target = RuntimeTargetIdentity.newBuilder().setKind("domain").setValue("example.com")
        .setPort(80).setProtocol("udp").setFamily("any").build()

    private fun source() = RuntimeEnhancementTargetCacheSource.newBuilder().setConfigurationRevision(hash)
        .setCatalogIdentitySha256(hash).setRecordSha256(hash).setScopeSha256(hash).setRuleSpace("captured-main")
        .setRuleFingerprint("captured-rule").setOriginalAdapter("Original").setNetworkContextId("captured-network")
        .setDnsContextId("captured-dns").setPublication(RuntimeEnhancementTargetCachePublication.newBuilder()
            .setOwnerEpoch("captured-owner").setArtifactSha256(hash).setNativeEpoch(1)
            .setRuleRevision("captured-rules").setProxyRevision("captured-proxies"))

    private fun path(candidate: String = branch, level: String = "bidirectional", generation: Long = 1) =
        RuntimeEnhancementTargetCachePathSummary.newBuilder().setIdentityKind("scoped_branch").setCandidateIdentity(candidate)
            .setPath(RuntimeTargetPath.newBuilder().setType("node").setName("opaque-$candidate").setGraphGeneration(generation))
            .setLevel(level).setRetainedEventCount(1).setSummary(RuntimeTargetLayerSummary.newBuilder().setState("available")
                .setSuccessCount(1).setConfidenceBps(8500).setLastObservedUnixMs(now - 10).setValidUntilUnixMs(now + 1000))

    private fun attempt(id: String = "captured-udp-1", candidate: String = branch, peer: String = "198.51.100.10") =
        RuntimeEnhancementDatagramAttempt.newBuilder().setIdentityKind("scoped_branch").setAttemptId(id)
            .setCandidateIdentity(candidate).setStage("matched_bidirectional").setPeerIp(peer).setPeerPort(80)
            .setSentBytes(7).setReceivedBytes(11).setStartedAtUnixMs(now - 50).setObservedAtUnixMs(now - 10)
            .setValidUntilUnixMs(now + 1000).addAdapterChain("captured-leaf").addAdapterChain("Original")

    private fun entry() = RuntimeEnhancementTargetCacheEntry.newBuilder().setId(hash).setRecordId("egr1:" + "a".repeat(32))
        .setTarget(target).setObservedAtUnixMs(now - 10).setValidUntilUnixMs(now + 1000).setSource(source())
        .addPaths(path()).setDatagramAttemptLimit(16).addDatagramAttempts(attempt())

    private fun validate(entries: List<RuntimeEnhancementTargetCacheEntry>, continuation: Boolean = false): ExecuteResponse {
        val command = ReadRuntimeEnhancementTargetCacheRequest.newBuilder()
        if (continuation) command.setPageToken("recpc1_" + "B".repeat(32)) else command.setFirst(
            RuntimeEnhancementTargetCachePageFirst.newBuilder().setProfileId("profile").setPageSize(8))
        val offset = if (continuation) 1 else 0
        val page = ReadRuntimeEnhancementTargetCacheResponse.newBuilder().setProfileId("profile")
            .setSourceStateVersion(StateVersion.newBuilder().setLineage("s1:" + "a".repeat(32)).setGeneration(2))
            .setCacheRevision(hash).setReadRevision(hash).setSnapshotId("recps1_" + "A".repeat(32))
            .setSnapshotUnixMs(now).setComplete(true).setOffset(offset).setTotalEntries(entries.size + offset)
            .setNextOffset(entries.size + offset).addAllEntries(entries)
        val response = ExecuteResponse.parseFrom(ExecuteResponse.newBuilder().setReadRuntimeEnhancementTargetCache(page).build().toByteArray())
        AndroidEnhancementTargetCacheValidation.result(ExecuteRequest.newBuilder().setReadRuntimeEnhancementTargetCache(command).build(), response)
        return response
    }

    private fun valid(value: RuntimeEnhancementTargetCacheEntry.Builder, continuation: Boolean = false) =
        validate(listOf(value.build()), continuation)

    private fun reject(value: RuntimeEnhancementTargetCacheEntry.Builder) =
        assertThrows(AndroidControlV1ProviderDataException::class.java) { valid(value) }

    @Test fun `matched UDP preserves exact counters chain and original captured times`() {
        val value = entry().build()
        val original = value.toByteArray()
        for (continuation in listOf(false, true)) {
            val observed = validate(listOf(value), continuation).readRuntimeEnhancementTargetCache.entriesList.single()
            assertEquals(value, observed)
            assertEquals("matched_bidirectional", observed.datagramAttemptsList.single().stage)
            assertEquals(listOf("captured-leaf", "Original"), observed.datagramAttemptsList.single().adapterChainList)
            assertEquals(now - 50, observed.datagramAttemptsList.single().startedAtUnixMs)
            assertEquals(now + 1000, observed.datagramAttemptsList.single().validUntilUnixMs)
            assertEquals(0, observed.pathsList.single().summary.latencyP50Ms)
            assertFalse(observed.hasTransfer())
            assertEquals(0, observed.setupPriorsCount)
            assertEquals(0, observed.responseStartPriorsCount)
        }
        assertArrayEquals(original, value.toByteArray())
    }

    @Test fun `uint64 maximum high bit and native generation stay exact without signed rejection`() {
        for ((sent, received) in listOf(-1L to -1L, Long.MIN_VALUE to Long.MAX_VALUE)) {
            val value = entry().setSource(source().setPublication(source().publication.toBuilder().setNativeEpoch(-1L)))
                .setPaths(0, path(generation = -1L)).setDatagramAttempts(0, attempt().setSentBytes(sent).setReceivedBytes(received))
            val observed = valid(value).readRuntimeEnhancementTargetCache.entriesList.single()
            assertEquals(sent, observed.datagramAttemptsList.single().sentBytes)
            assertEquals(received, observed.datagramAttemptsList.single().receivedBytes)
            assertEquals(-1L, observed.pathsList.single().path.graphGeneration)
            assertEquals(-1L, observed.source.publication.nativeEpoch)
            if (sent == -1L) assertEquals("18446744073709551615", java.lang.Long.toUnsignedString(observed.datagramAttemptsList.single().sentBytes))
        }
        reject(entry().setDatagramAttempts(0, attempt().setSentBytes(0)))
        reject(entry().setDatagramAttempts(0, attempt().setReceivedBytes(0)))
        reject(entry().setPaths(0, path(generation = 0)))
        reject(entry().setSource(source().setPublication(source().publication.toBuilder().setNativeEpoch(0))))
    }

    @Test fun `sixteen total rows across eight candidates remain bounded rather than per candidate`() {
        val maximum = entry().clearPaths().clearDatagramAttempts()
        for (index in 0..7) {
            val candidate = "branch-$index"
            maximum.addPaths(path(candidate))
            for (row in 0..1) maximum.addDatagramAttempts(attempt("udp-$index-$row", candidate))
        }
        assertEquals(16, valid(maximum).readRuntimeEnhancementTargetCache.entriesList.single().datagramAttemptsCount)
        valid(maximum.clone().setDatagramAttemptsTruncated(true))
        reject(maximum.clone().addDatagramAttempts(attempt("overflow", "branch-0")))
        reject(maximum.clone().setDatagramAttemptLimit(0))
        reject(maximum.clone().setDatagramAttemptLimit(17))
        reject(maximum.clone().setDatagramAttemptLimit(-1))
    }

    @Test fun `empty legacy and filtered coverage are metadata not authority`() {
        for (limit in listOf(0, 16)) valid(entry().clearDatagramAttempts().setDatagramAttemptLimit(limit))
        valid(entry().clearDatagramAttempts().setDatagramAttemptsTruncated(true))
        valid(entry().clearDatagramAttempts().setTarget(target.toBuilder().setProtocol("tcp")))
        reject(entry().clearDatagramAttempts().setDatagramAttemptLimit(0).setDatagramAttemptsTruncated(true))
        reject(entry().clearDatagramAttempts().setTarget(target.toBuilder().setProtocol("tcp")).setDatagramAttemptsTruncated(true))
        reject(entry().setDatagramAttemptLimit(0))
    }

    @Test fun `candidate and every same candidate path generation join only within its own entry`() {
        valid(entry().addPaths(path(level = "dial")))
        reject(entry().setDatagramAttempts(0, attempt(candidate = "foreign")))
        reject(entry().setDatagramAttempts(0, attempt().setIdentityKind("node")))
        for (changed in listOf(path().path.toBuilder().setName("foreign-path"), path().path.toBuilder().setType("proxy_group"),
            path().path.toBuilder().setGraphGeneration(2))) {
            reject(entry().addPaths(path(level = "dial").setPath(changed)))
        }
        val foreign = entry().setId("sha256:" + "b".repeat(64)).setRecordId("egr1:" + "b".repeat(32))
            .clearPaths().addPaths(path("foreign")).build()
        assertThrows(AndroidControlV1ProviderDataException::class.java) { validate(listOf(entry().build(), foreign)) }
    }

    @Test fun `attempt identity is unique bounded and never a TCP TLS HTTP or application label`() {
        reject(entry().addDatagramAttempts(attempt()))
        for (id in listOf("", " udp", "udp\nsecret", "x".repeat(257))) reject(entry().setDatagramAttempts(0, attempt(id)))
        for (stage in listOf("", "adapter_return", "datagram_bidirectional", "target_tcp_connected", "tls", "http", "application"))
            reject(entry().setDatagramAttempts(0, attempt().setStage(stage)))
        reject(entry().setTarget(target.toBuilder().setProtocol("tcp")))
        reject(entry().clearSource())
    }

    @Test fun `QUIC fallback and verified timeout survive the Android cache validator`() {
        val fallback = attempt().setQuicInitialState("quic_v2_initial").setFirstReplyElapsedMs(19)
            .setQuicInitialFallbackUsed(true).setQuicInitialAttemptCount(2)
        val received = valid(entry().setDatagramAttempts(0, fallback)).readRuntimeEnhancementTargetCache
            .entriesList.single().datagramAttemptsList.single()
        assertEquals(fallback.build(), received)
        reject(entry().setDatagramAttempts(0, fallback.clone().setQuicInitialAttemptCount(1)))
        reject(entry().setDatagramAttempts(0, fallback.clone().setQuicInitialState("non_quic")))

        val timedOut = attempt().setStage("quic_initial_timeout").setQuicInitialState("quic_v1_initial")
            .setQuicInitialAttemptCount(1).clearReceivedBytes()
        val history = entry().setPaths(0, path(level = "dial")).setDatagramAttempts(0, timedOut)
        assertEquals(timedOut.build(), valid(history).readRuntimeEnhancementTargetCache.entriesList.single().datagramAttemptsList.single())
        reject(history.clone().setDatagramAttempts(0, timedOut.clone().setReceivedBytes(1)))
        reject(history.clone().setDatagramAttempts(0, timedOut.clone().setQuicInitialAttemptCount(0)))
        reject(entry().setDatagramAttempts(0, timedOut))
    }

    @Test fun `numeric canonical IPv4 IPv6 mapped and nonprivate unicast match Core spelling only`() {
        for (peer in listOf("198.51.100.10", "240.0.0.1", "0.1.2.3", "2001:db8::1", "2001::1:0:0:1:1", "::ffff:198.51.100.10"))
            valid(entry().setDatagramAttempts(0, attempt(peer = peer)))
        for (peer in listOf("example.com", "198.051.100.10", "198.51.100.10:80", "2001:DB8::1", "2001:db8:0:0:0:0:0:1",
            "2001:db8::1%zone", "[2001:db8::1]", "::ffff:c633:640a", "0.0.0.0", "127.0.0.1", "10.0.0.1", "172.16.0.1",
            "192.168.0.1", "169.254.0.1", "224.0.0.1", "239.1.2.3", "255.255.255.255", "::", "::1", "fe80::1", "fc00::1", "fd00::1", "ff02::1"))
            reject(entry().setDatagramAttempts(0, attempt(peer = peer)))
        for (port in listOf(0, 81, 65536, -1)) reject(entry().setDatagramAttempts(0, attempt().setPeerPort(port)))
    }

    @Test fun `peer family and IP target cannot borrow another target or numeric peer`() {
        for ((family, peer) in listOf("ipv4" to "198.51.100.10", "ipv6" to "2001:db8::1", "ipv6" to "::ffff:198.51.100.10"))
            valid(entry().setTarget(target.toBuilder().setFamily(family)).setDatagramAttempts(0, attempt(peer = peer)))
        reject(entry().setTarget(target.toBuilder().setFamily("ipv4")).setDatagramAttempts(0, attempt(peer = "2001:db8::1")))
        reject(entry().setTarget(target.toBuilder().setFamily("ipv6")))
        for ((kind, peer) in listOf("ipv4" to "198.51.100.10", "ipv6" to "2001:db8::1")) {
            val ip = target.toBuilder().setKind(kind).setValue(peer).setFamily(kind)
            valid(entry().setTarget(ip).setDatagramAttempts(0, attempt(peer = peer)))
            reject(entry().setTarget(ip).setDatagramAttempts(0, attempt(peer = if (kind == "ipv4") "198.51.100.11" else "2001:db8::2")))
        }
    }

    @Test fun `captured interval rejects future expired reversed and overflow time without renewing`() {
        valid(entry().setDatagramAttempts(0, attempt().setStartedAtUnixMs(now).setObservedAtUnixMs(now)))
        for (bad in listOf(attempt().setStartedAtUnixMs(0), attempt().setStartedAtUnixMs(now + 1), attempt().setObservedAtUnixMs(now + 1),
            attempt().setObservedAtUnixMs(now - 51), attempt().setValidUntilUnixMs(now), attempt().setValidUntilUnixMs(now - 10),
            attempt().setValidUntilUnixMs(now + 1001), attempt().setStartedAtUnixMs(-1), attempt().setValidUntilUnixMs(8_640_000_000_000_001L)))
            reject(entry().setDatagramAttempts(0, bad))
        valid(entry().setDatagramAttempts(0, attempt().setValidUntilUnixMs(now + 1)), continuation = true)
    }

    @Test fun `actual copied chain is bounded and validation does not reconstruct it from path names`() {
        valid(entry().setDatagramAttempts(0, attempt().clearAdapterChain().addAllAdapterChain((0..7).map { "captured-$it" })))
        reject(entry().setDatagramAttempts(0, attempt().clearAdapterChain()))
        reject(entry().setDatagramAttempts(0, attempt().clearAdapterChain().addAllAdapterChain((0..8).map { "captured-$it" })))
        for (name in listOf("", " leaf", "leaf\n", "x".repeat(257), "é".repeat(129)))
            reject(entry().setDatagramAttempts(0, attempt().setAdapterChain(0, name)))
    }

    private fun transfer(trial: Boolean = false): RuntimeEnhancementTargetTransferEvidence.Builder {
        val value = RuntimeEnhancementTargetTransferEvidence.newBuilder().setHistoricalOnly(true).setState("no_qualified_samples")
            .setCreatedAtUnixMs(now - 50).setValidUntilUnixMs(now + 1000).addAdoptions(
                RuntimeEnhancementTargetTransferAdoption.newBuilder().setAttemptId("captured-return").setCandidateIdentity(branch)
                    .setStage("adapter_return").setObservedAtUnixMs(now - 10).setSelection(RuntimeEnhancementTargetSelectionFacts.newBuilder()
                        .setRankBasis("original_rule_preferred").setActualAttemptLane("rank_selected").setSelectedCandidateIdentity(branch)))
        if (trial) value.setState("trial_issued").setTrial(RuntimeEnhancementTargetTransferTrialSummary.newBuilder()
            .setIdentitySha256(hash).setDecisionTrialIdentitySha256(hash).setBaselineIdentity("captured-baseline").setCandidateIdentity(branch)
            .setIssuedAtUnixMs(now - 40).setValidUntilUnixMs(now + 1000).setMaxNewConnections(3).setMaxConcurrentConnections(1).setDialTimeoutMs(1000))
        return value
    }

    @Test fun `UDP collecting and retirement coexist with a matched peer without a TCP trial`() {
        val summary = RuntimeEnhancementTargetTransferPathSummary.newBuilder().setIdentityKind("scoped_branch")
            .setCandidateIdentity(branch).setDirection("proxy").setSampleCount(1).setLowerBytesPerSecond(32000)
            .setUpperBytesPerSecond(32000).setFirstObservedUnixMs(now-100).setLastObservedUnixMs(now-100)
            .setMinSampleDurationMs(3000).setMaxSampleDurationMs(3000).setConsistentIdentity(true).addAdapterChain("proxy")
        val transfer = RuntimeEnhancementTargetTransferEvidence.newBuilder().setState("collecting").setHistoricalOnly(true)
            .setCreatedAtUnixMs(now-4000).setValidUntilUnixMs(now+1000).addPaths(summary)
        valid(entry().setTransfer(transfer))
        reject(entry().setTransfer(transfer.clone().setPaths(0,summary.clone().setTrialSampleCount(1))))
        val retired = transfer.clone().setState("preference_retired").clearPaths().setWithdrawal(
            RuntimeEnhancementTargetTransferWithdrawal.newBuilder().setReasonCode("udp_upload_dominant")
                .setAttemptId("retired-association").setObservedAtUnixMs(now-20))
        valid(entry().setTransfer(retired))
        val race = RuntimeEnhancementTLSHelloRace.newBuilder().setPrimaryCandidateIdentity("a").setSecondaryCandidateIdentity("b")
            .setWinnerCandidateIdentity("b").setWinnerAttemptId("real-attempt").setClientHelloToServerHelloUs(1560).setObservedAtUnixMs(now-5)
        reject(entry().setLastTlsHelloRace(race))
        val tcp=entry().clearDatagramAttempts().setDatagramAttemptLimit(0).setTarget(target.toBuilder().setProtocol("tcp"))
        valid(tcp.setLastTlsHelloRace(race))
        reject(tcp.setLastTlsHelloRace(race.setWinnerCandidateIdentity("foreign")))
    }
    @Test fun `UDP attempts cannot mix even structurally valid inert TCP transfer or trial`() {
        for (trial in listOf(false, true)) {
            reject(entry().clearDatagramAttempts().setTransfer(transfer(trial)))
            reject(entry().setTransfer(transfer(trial)))
        }
        reject(entry().addSetupPriors(RuntimeEnhancementProxySetupPrior.newBuilder()))
        reject(entry().addResponseStartPriors(RuntimeEnhancementResponseStartPrior.newBuilder()))
    }
}
