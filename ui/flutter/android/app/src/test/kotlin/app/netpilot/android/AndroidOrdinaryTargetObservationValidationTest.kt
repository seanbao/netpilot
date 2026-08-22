package app.netpilot.android

import app.netpilot.contract.v1.*
import java.io.File
import org.junit.Assert.*
import org.junit.Assume.assumeTrue
import org.junit.Test

/** Wire controls only; only the separately supplied exact PB pairs prove producer consumption. */
class AndroidOrdinaryTargetObservationValidationTest {
    private val hash = "sha256:" + "a".repeat(64)
    private val subject = "sha256:" + "b".repeat(64)
    private val now = 1_800_000_000_000L
    private val target = RuntimeTargetIdentity.newBuilder().setKind("domain").setValue("ordinary.example")
        .setPort(80).setProtocol("udp").setFamily("any").build()
    private fun version(generation: Long = 5) = StateVersion.newBuilder().setLineage("s1:" + "a".repeat(32)).setGeneration(generation)
    private fun read(selected: Boolean = true) = ExecuteRequest.newBuilder().setReadRuntimeTargetEvidence(
        ReadRuntimeTargetEvidenceRequest.newBuilder().setFirstPage(RuntimeTargetEvidenceFirstPage.newBuilder()
            .setProfileId("profile").setPageSize(if (selected) 2 else 8).apply {
                if (selected) setTarget(this@AndroidOrdinaryTargetObservationValidationTest.target)
            })).build()
    private fun source() = RuntimeOrdinaryTargetObservationSource.newBuilder().setProfileId("profile").setProfileContentSha256(hash)
        .setConfigurationRevision(hash).setIdentitySha256(hash).setDnsContextId("original-dns")
        .setIssuedAtUnixMs(now - 100).setValidUntilUnixMs(now + 30000)
        .setPublication(RuntimeEnhancementTargetCachePublication.newBuilder().setOwnerEpoch("original-owner")
            .setArtifactSha256(hash).setNativeEpoch(1).setRuleRevision(hash).setProxyRevision(hash))
        .setNetworkContext(RuntimeNetworkContextSnapshot.newBuilder().setAndroidNetworkGeneration(7).setRevision(3)
            .setDnsEpoch(2).setRouteEpoch(1).setTransport(RuntimeNetworkTransport.RUNTIME_NETWORK_TRANSPORT_WIFI)
            .setIpv4Available(true).setIpv6Available(true))
    private fun metadata() = RuntimeOrdinaryTargetObservationMetadata.newBuilder().setSource(source()).setInboundId(hash)
        .setPeerIp("127.0.0.1").setPeerPort(80).setSentBytes(7).setReceivedBytes(11).setMatchedDatagram(true)
        .setDiagnosticUntilUnixMs(now - 10 + 300000)
    private fun event() = RuntimeTargetEvent.newBuilder().setSchemaVersion(1).setAttemptId("original-native:1").setStage("settled")
        .setHost("ordinary.example").setHostSource("explicit").setHostConfidence("observed").setOriginalIp("127.0.0.1")
        .setDestinationIp("127.0.0.1").setDestinationPort(80).setTransport("udp").setInboundType("Inner")
        .setResolutionKind("concrete_rule").setResolutionMode("rule").setRuleSpace("main").setRuleIndexKnown(true)
        .setRuleFingerprint(hash).setOriginalAdapter("DIRECT").setCandidateAdapter("DIRECT").setActualAdapter("DIRECT")
        .addAdapterChain("DIRECT").setStartedUnixNs((now - 50) * 1000000).setObservedUnixNs((now - 10) * 1000000)
        .setEndedUnixNs((now - 10) * 1000000).setElapsedNs(40000000).setOwnerEpoch("original-owner").setNativeEpoch(1)
        .setRuleRevision(hash).setProxyRevision(hash).setDialOutcome("returned_packet_connection")
        .setDisposition("bidirectional_datagram").setOrdinaryObservation(metadata())
    private fun item() = RuntimeTargetEvidenceItem.newBuilder().setObservationOnly(true).setObservationSourceSha256(subject)
        .setTarget(RuntimeTargetSummary.newBuilder().setTarget(target).setRetainedEventCount(1))
        .setDetail(RuntimeTargetEvidenceDetail.newBuilder().setRawEvent(event()))
    private fun page(selected: Boolean = true) = ReadRuntimeTargetEvidenceResponse.newBuilder().setProfileId("profile")
        .setSourceStateVersion(version()).setConfigurationRevision(hash).setScopeStatus("native_observation").setObservationOnly(true)
        .setSnapshotId("rts1_" + "A".repeat(32)).setSnapshotUnixMs(now).setTotalRetainedItems(1).setComplete(true)
        .setRetention(RuntimeTargetRetention.newBuilder().setRetainedScopeOnly(true).setRawEventLimit(256))
        .apply { if (selected) setSelectedTarget(target) }.addItems(if (selected) item() else item().clearDetail())
    private fun valid(value: ReadRuntimeTargetEvidenceResponse.Builder, selected: Boolean = true) {
        val command = read(selected)
        AndroidRuntimeTargetValidation.request(command)
        AndroidRuntimeTargetValidation.result(command, ExecuteResponse.newBuilder().setReadRuntimeTargetEvidence(value).build())
    }
    private fun reject(value: ReadRuntimeTargetEvidenceResponse.Builder) =
        assertThrows(AndroidControlV1ProviderDataException::class.java) { valid(value) }
    private fun withEvent(value: RuntimeTargetEvent.Builder) = page().setItems(0, item().setDetail(RuntimeTargetEvidenceDetail.newBuilder().setRawEvent(value)))

    @Test fun `raw list detail and mixed pages never borrow learning authority`() {
        valid(page())
        valid(page(false), selected = false)
        val mixed = page().setObservationOnly(false).setScopeStatus("retained").setTotalRetainedItems(2)
            .setScope(RuntimeTargetLearningScope.newBuilder().setProfileId("profile").setIdentitySha256(hash)
                .setConfigurationRevision(hash).setEpoch(2))
            .addItems(RuntimeTargetEvidenceItem.newBuilder().setTarget(RuntimeTargetSummary.newBuilder().setTarget(target).setEpoch(3))
                .setDetail(RuntimeTargetEvidenceDetail.getDefaultInstance()))
        valid(mixed)
        reject(page().setScope(mixed.scope))
        reject(page().setCurrentNetworkVerified(true))
        reject(page().setScopeStatus("current"))
        reject(page().setObservationOnly(false))
        reject(page().setItems(0, item().setObservationOnly(false)))
    }

    @Test fun `raw flags forbid lease epochs layers summaries observations transfers and recent results`() {
        val summary = item().target
        for (bad in listOf(summary.toBuilder().setEpoch(1), summary.toBuilder().setIssuedAtUnixMs(now),
            summary.toBuilder().setLastUsedUnixMs(now), summary.toBuilder().setRetainedRecordCount(1),
            summary.toBuilder().setRecentResult(RuntimeTargetRecentResult.getDefaultInstance()))) reject(page().setItems(0, item().setTarget(bad)))
        for (bad in listOf(RuntimeTargetEvidenceDetail.newBuilder().setRawEvent(event()).setPath(RuntimeTargetPath.getDefaultInstance()),
            RuntimeTargetEvidenceDetail.newBuilder().setRawEvent(event()).setLevel("tls"),
            RuntimeTargetEvidenceDetail.newBuilder().setRawEvent(event()).setSummary(RuntimeTargetLayerSummary.getDefaultInstance()),
            RuntimeTargetEvidenceDetail.newBuilder().setRawEvent(event()).setObservation(RuntimeTargetObservationFact.getDefaultInstance()),
            RuntimeTargetEvidenceDetail.newBuilder().setRawEvent(event()).setVerificationId("fake-success"),
            RuntimeTargetEvidenceDetail.newBuilder().setRawEvent(event()).setDiscardedThroughUnixMs(1),
            RuntimeTargetEvidenceDetail.newBuilder())) reject(page().setItems(0, item().setDetail(bad)))
        reject(page().setItems(0, item().setTransfer(RuntimeTargetTransferEvidence.getDefaultInstance())))
        reject(page().setItems(0, item().setObservationSourceSha256("bad")))
    }

    @Test fun `original source publication network profile and event remain exact`() {
        for (bad in listOf(source().clearPublication(), source().clearNetworkContext(), source().setProfileId("foreign"),
            source().setConfigurationRevision("bad"), source().setIdentitySha256("bad"), source().setDnsContextId(""),
            source().setPublication(source().publication.toBuilder().setNativeEpoch(0)),
            source().setPublication(source().publication.toBuilder().setOwnerEpoch("foreign")),
            source().setNetworkContext(source().networkContext.toBuilder().setRouteEpoch(0)),
            source().setNetworkContext(source().networkContext.toBuilder().setTransportValue(99)),
            source().setNetworkContext(source().networkContext.toBuilder().setIpv4Available(false).setIpv6Available(false))))
            reject(withEvent(event().setOrdinaryObservation(metadata().setSource(bad))))
        // Historical configuration stays original rather than relabelled to today's page.
        valid(page().setConfigurationRevision("sha256:" + "c".repeat(64)))
        reject(withEvent(event().setNativeEpoch(2)))
        reject(withEvent(event().setRuleRevision("sha256:" + "c".repeat(64))))
        reject(withEvent(event().setHost("foreign.example")))
        reject(withEvent(event().setDestinationPort(81)))
    }

    @Test fun `historical rule type and safe source facts are optional and never relabelled to current configuration`() {
        valid(page()) // Old records remain readable with all new fields absent.
        val recorded = event().setRuleType("RuleSet").setRuleProviderName("office-domains").setRuleProviderRevision(hash)
            .setOrdinaryObservation(metadata().setConfigurationSourceKind("file").setConfigurationSourceName("出差 2026.yaml"))
        val oldConfiguration = withEvent(recorded).setConfigurationRevision("sha256:" + "c".repeat(64))
        valid(oldConfiguration)
        val copied = ReadRuntimeTargetEvidenceResponse.parseFrom(oldConfiguration.build().toByteArray()).itemsList.single().detail.rawEvent
        assertEquals("RuleSet", copied.ruleType)
        assertEquals("office-domains", copied.ruleProviderName)
        assertEquals(hash, copied.ruleProviderRevision)
        assertEquals("出差 2026.yaml", copied.ordinaryObservation.configurationSourceName)
        assertEquals(hash, copied.ordinaryObservation.source.configurationRevision)
        valid(withEvent(event().setRuleType("Domain")))
        valid(withEvent(event().setRuleType("Match")))
        valid(withEvent(event().setRuleType("RuleSet").setRuleProviderName("\uFEFFe\u0301")))
        for (name in listOf("Office-2026.yaml", "出差 2026.yaml", "\u3400\u4DBF\u4E00\u9FFF.yaml"))
            valid(withEvent(event().setOrdinaryObservation(metadata().setConfigurationSourceKind("file").setConfigurationSourceName(name))))
        valid(withEvent(event().setOrdinaryObservation(metadata().setConfigurationSourceKind("unknown"))))
        valid(withEvent(event().setOrdinaryObservation(metadata().setConfigurationSourceKind("subscription").setSubscriptionUrlSha256(hash))))
    }

    @Test fun `historical metadata rejects URL paths credentials invented types and inconsistent provider facts`() {
        for (bad in listOf(event().setRuleType("DOMAIN"), event().setRuleType("future-rule"),
            event().setRuleProviderName("office"), event().setRuleType("Domain").setRuleProviderName("office"),
            event().setRuleType("RuleSet").setRuleProviderRevision(hash),
            event().setRuleType("RuleSet").setRuleProviderName("office").setRuleProviderRevision("revision-current"))) reject(withEvent(bad))
        for (name in listOf("https://example.test/private?token=x", "/private/rules", "folder\\rules", "a@b", "a#b", "a%b",
            "a&b", "a=b", "a\nb", " leading", "\u0085leading", "\u00A0leading", "trailing\u3000", ".", "..", "界".repeat(86)))
            reject(withEvent(event().setRuleType("RuleSet").setRuleProviderName(name)))
        for (name in listOf("https://example.test/config?token=x", "/private/config.yaml", "folder\\config", "access_token.yaml",
            "Password.yaml", "a?b", "a\nb", " trailing ", ".", "..", "界".repeat(43),
            "é.yaml", "e\u0301.yaml", "\uD804\uDF02.yaml", "\uD839\uDCD0.yaml", "\uD804\uDF50.yaml", "\uFEFFoffice.yaml"))
            reject(withEvent(event().setOrdinaryObservation(metadata().setConfigurationSourceKind("file").setConfigurationSourceName(name))))
        for (bad in listOf(metadata().setConfigurationSourceName("orphan.yaml"),
            metadata().setSubscriptionUrlSha256(hash), metadata().setConfigurationSourceKind("other"),
            metadata().setConfigurationSourceKind("unknown").setConfigurationSourceName("inferred.yaml"),
            metadata().setConfigurationSourceKind("file").setSubscriptionUrlSha256(hash),
            metadata().setConfigurationSourceKind("subscription"),
            metadata().setConfigurationSourceKind("subscription").setSubscriptionUrlSha256(hash).setConfigurationSourceName("inferred"),
            metadata().setConfigurationSourceKind("subscription").setSubscriptionUrlSha256("https://example.test/config")))
            reject(withEvent(event().setOrdinaryObservation(bad)))
    }

    @Test fun `original capture may expire but only its fixed three hundred second history remains`() {
        valid(withEvent(event().setOrdinaryObservation(metadata().setSource(source().setValidUntilUnixMs(now - 1)))))
        reject(withEvent(event().setOrdinaryObservation(metadata().setSource(source().setValidUntilUnixMs(now - 10)))))
        reject(withEvent(event().setOrdinaryObservation(metadata().setDiagnosticUntilUnixMs(now + 300000))))
        reject(withEvent(event().setObservedUnixNs((now + 1) * 1000000)))
        reject(withEvent(event().setStartedUnixNs(0)))
        reject(withEvent(event().setEndedUnixNs((now + 1) * 1000000)))
        reject(withEvent(event().setElapsedNs(120000000001)))
        reject(page().setSnapshotUnixMs(now - 10 + 300000))
    }

    @Test fun `peer match is numeric exact and UDP unknown is neither success nor target failure`() {
        for (peer in listOf("127.0.0.1", "192.168.1.2", "fe80::1", "::1", "::ffff:127.0.0.1"))
            valid(withEvent(event().setOrdinaryObservation(metadata().setPeerIp(peer))))
        for (peer in listOf("example.test", "127.00.0.1", "2001:DB8::1", "fe80::1%zone", "0.0.0.0", "::", "224.0.0.1", "ff02::1"))
            reject(withEvent(event().setOrdinaryObservation(metadata().setPeerIp(peer))))
        reject(withEvent(event().setOrdinaryObservation(metadata().setPeerPort(81))))
        reject(withEvent(event().setOrdinaryObservation(metadata().setSentBytes(0))))
        reject(withEvent(event().setOrdinaryObservation(metadata().setReceivedBytes(0))))
        val unknown = metadata().setMatchedDatagram(false).clearPeerIp().setPeerPort(0).setSentBytes(0).setReceivedBytes(0)
        valid(withEvent(event().setDisposition("association_only").setOrdinaryObservation(unknown)))
        reject(withEvent(event().setOrdinaryObservation(unknown)))
        reject(withEvent(event().setDisposition("association_only").setOrdinaryObservation(unknown.clone().setReceivedBytes(1))))
        reject(withEvent(event().setDialOutcome("returned_connection")))
    }

    @Test fun `unsigned counters epochs and UID presence are copied not converted or inferred`() {
        for (uid in listOf<Int?>(null, 0, -1)) {
            val meta = metadata().setSentBytes(-1L).setReceivedBytes(Long.MIN_VALUE)
                .setSource(source().setPublication(source().publication.toBuilder().setNativeEpoch(-1L)))
            if (uid == null) meta.clearUid() else meta.setUid(uid)
            val raw = event().setNativeEpoch(-1L).setOrdinaryObservation(meta)
            val value = page().setItems(0, item().setDetail(RuntimeTargetEvidenceDetail.newBuilder().setRawEvent(raw))).build()
            val copy = ReadRuntimeTargetEvidenceResponse.parseFrom(value.toByteArray())
            valid(copy.toBuilder())
            val copied = copy.itemsList.single().detail.rawEvent.ordinaryObservation
            assertEquals(-1L, copied.sentBytes)
            assertEquals(Long.MIN_VALUE, copied.receivedBytes)
            assertEquals(uid != null, copied.hasUid())
            if (uid != null) assertEquals(uid.toInt(), copied.uid)
            assertArrayEquals(value.toByteArray(), copy.toByteArray())
        }
    }

    @Test fun `raw event cannot carry any plan manual lease or transfer trial markers`() {
        for (bad in listOf(event().setPlanIdentity(hash), event().setPlanGeneration(1), event().setTargetScopeIdentity(hash),
            event().setTargetScopeEpoch(1), event().setTargetEpoch(1), event().setRouteSelectionKind("temporary"),
            event().setTemporaryRecordId("record"), event().setTemporaryRecordRevision(1), event().setTemporaryExecutionIdentitySha256(hash),
            event().setTemporaryRoutesEpoch(1), event().setPersistentRecordId("record"), event().setPersistentRecordRevision(1),
            event().setPersistentExecutionIdentitySha256(hash), event().setPersistentRoutesEpoch(1), event().setTransferTrialIdentitySha256(hash)))
            reject(withEvent(bad))
    }

    private fun clear() = ExecuteRequest.newBuilder().setClearRuntimeTargetEvidence(ClearRuntimeTargetEvidenceRequest.newBuilder()
        .setProfileId("profile").setTarget(target).setExpectedConfigurationRevision(hash).setObservationOnly(true)
        .setExpectedObservationSourceSha256(subject).setExpectedStateVersion(version())).build()
    private fun clearResponse() = ExecuteResponse.newBuilder().setClearRuntimeTargetEvidence(ClearRuntimeTargetEvidenceResponse.newBuilder()
        .setProfileId("profile").setMutation(MutationReceipt.newBuilder().setState(MutationState.MUTATION_STATE_COMMITTED).setStateVersion(version(7)))
        .setResult(RuntimeTargetClearResult.newBuilder().setConfigurationRevision(hash).setTarget(target).setObservationOnly(true)
            .setObservationSourceSha256("sha256:" + "c".repeat(64))))

    @Test fun `ordinary clear owns exact subject state config and excludes legacy CAS`() {
        val command = clear()
        AndroidRuntimeTargetValidation.request(command)
        AndroidRuntimeTargetValidation.result(command, clearResponse().build())
        for (bad in listOf(command.clearRuntimeTargetEvidence.toBuilder().clearExpectedStateVersion(),
            command.clearRuntimeTargetEvidence.toBuilder().setExpectedObservationSourceSha256("bad"),
            command.clearRuntimeTargetEvidence.toBuilder().setExpectedScopeIdentitySha256(hash),
            command.clearRuntimeTargetEvidence.toBuilder().setExpectedScopeEpoch(1),
            command.clearRuntimeTargetEvidence.toBuilder().setExpectedTargetEpoch(1),
            command.clearRuntimeTargetEvidence.toBuilder().setObservationOnly(false))) assertThrows(AndroidControlV1ProviderDataException::class.java) {
            AndroidRuntimeTargetValidation.request(ExecuteRequest.newBuilder().setClearRuntimeTargetEvidence(bad).build())
        }
        val original = clearResponse().clearRuntimeTargetEvidence
        for (bad in listOf(original.result.toBuilder().setTargetEpoch(1), original.result.toBuilder().setPreviousTargetEpoch(1),
            original.result.toBuilder().setScopeEpoch(1), original.result.toBuilder().setScopeIdentitySha256(hash),
            original.result.toBuilder().setObservationOnly(false), original.result.toBuilder().setAppliesToNewConnections(true),
            original.result.toBuilder().setTarget(target.toBuilder().setPort(81)), original.result.toBuilder().setConfigurationRevision(subject),
            original.result.toBuilder().setObservationSourceSha256("bad"))) assertThrows(AndroidControlV1ProviderDataException::class.java) {
            AndroidRuntimeTargetValidation.result(command, clearResponse().setClearRuntimeTargetEvidence(original.toBuilder().setResult(bad)).build())
        }
        for (mutation in listOf(original.mutation.toBuilder().setState(MutationState.MUTATION_STATE_RESERVED),
            original.mutation.toBuilder().setStateVersion(version(4)), original.mutation.toBuilder().setStateVersion(version(7).setLineage("s1:" + "b".repeat(32)))))
            assertThrows(AndroidControlV1ProviderDataException::class.java) {
                AndroidRuntimeTargetValidation.result(command, clearResponse().setClearRuntimeTargetEvidence(original.toBuilder().setMutation(mutation)).build())
            }
    }

    @Test fun `actual normal held UDP4 and UDP6 read clear same bytes consume unchanged headers`() {
        val directory = System.getenv("NETPILOT_ORDINARY_TARGET_FIXTURE_DIR")
        assumeTrue("current actual Native Core producer fixture must be supplied", directory != null)
        for (family in listOf("udp4", "udp6")) {
            for (operation in listOf("", ".clear")) {
                val requestBytes = File(directory!!, "$family$operation.request.pb").readBytes()
                val responseBytes = File(directory, "$family$operation.response.pb").readBytes()
                val request = RequestEnvelope.parseFrom(requestBytes)
                val response = ResponseEnvelope.parseFrom(responseBytes)
                assertEquals(1, request.protocolVersion)
                assertEquals(1, response.protocolVersion)
                assertEquals(SchemaMetadata.SCHEMA_FINGERPRINT, request.schemaFingerprint)
                assertEquals(request.schemaFingerprint, response.schemaFingerprint)
                assertEquals(request.requestId, response.requestId)
                assertFalse(response.hasError())
                assertTrue(request.hasExecute() && response.hasExecute())
                AndroidRuntimeTargetValidation.request(request.execute)
                AndroidRuntimeTargetValidation.result(request.execute, response.execute)
                if (operation.isEmpty()) {
                    val page = response.execute.readRuntimeTargetEvidence
                    assertTrue(page.observationOnly)
                    assertFalse(page.hasScope() || page.currentNetworkVerified)
                    assertTrue(page.itemsCount > 0)
                    val raw = page.itemsList.first().detail.rawEvent
                    assertTrue(raw.hasOrdinaryObservation() && raw.ordinaryObservation.matchedDatagram)
                    assertEquals(0L, page.itemsList.first().target.epoch)
                    assertEquals(raw.destinationPort, raw.ordinaryObservation.peerPort)
                } else {
                    val actual = response.execute.clearRuntimeTargetEvidence
                    assertEquals(request.mutationRef, actual.mutation.ref)
                    assertTrue(actual.result.observationOnly)
                    assertFalse(actual.result.appliesToNewConnections)
                    assertEquals(0L, actual.result.targetEpoch)
                    assertTrue(actual.mutation.stateVersion.generation > request.execute.clearRuntimeTargetEvidence.expectedStateVersion.generation)
                }
                assertArrayEquals(requestBytes, File(directory, "$family$operation.request.pb").readBytes())
                assertArrayEquals(responseBytes, File(directory, "$family$operation.response.pb").readBytes())
            }
        }
    }
}
