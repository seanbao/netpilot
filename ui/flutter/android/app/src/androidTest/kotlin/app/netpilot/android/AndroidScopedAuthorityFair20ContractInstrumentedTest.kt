package app.netpilot.android

import android.util.Base64
import androidx.test.ext.junit.runners.AndroidJUnit4
import app.netpilot.contract.v1.*
import org.json.JSONArray
import org.json.JSONObject
import org.junit.Test
import org.junit.runner.RunWith

/** Pure schedule/report negative controls. No profile, socket or native state. */
@RunWith(AndroidJUnit4::class)
class AndroidScopedAuthorityFair20ContractInstrumentedTest {
    @Test fun scrubbedLearningCurrentnessStaysPendingUntilOneCompleteKnownTruePage() {
        val f = learningPageFixture()
        val unknown = listOf(f.entry.toBuilder().setTransfer(f.entry.transfer.toBuilder().clearCurrent()).build(),
            f.withCurrent(RuntimeEnhancementTargetTransferCurrent.getDefaultInstance()),
            f.withCurrent(RuntimeEnhancementTargetTransferCurrent.newBuilder().setSourceCurrent(true).build()),
            f.withCurrent(RuntimeEnhancementTargetTransferCurrent.newBuilder().setPermissionCurrent(true).build()))
        for (entry in unknown) {
            val original = entry.toByteArray()
            check(f.identity(entry) && entry.transfer.adoptionsCount == 1)
            check(!fair20LearningPageCurrentness(entry, LEARNING_NOW) && !f.strict(entry))
            check(original.contentEquals(entry.toByteArray())) { "unknown page was rewritten" }
        }
        // Two incomplete pages cannot contribute one flag each to a success.
        check(!fair20LearningPageCurrentness(unknown[2], LEARNING_NOW) && !fair20LearningPageCurrentness(unknown[3], LEARNING_NOW))
        val complete = f.withCurrent(RuntimeEnhancementTargetTransferCurrent.newBuilder()
            .setSourceCurrent(true).setPermissionCurrent(true).setReceiptCustodyCurrent(false).build())
        check(f.identity(complete) && fair20LearningPageCurrentness(complete, LEARNING_NOW) && f.strict(complete))
    }

    @Test fun explicitFalseLearningCurrentnessRejectsEvenWhenTheOtherFacetIsUnknown() {
        val f = learningPageFixture()
        for (current in listOf(RuntimeEnhancementTargetTransferCurrent.newBuilder().setSourceCurrent(false).build(),
            RuntimeEnhancementTargetTransferCurrent.newBuilder().setPermissionCurrent(false).build(),
            RuntimeEnhancementTargetTransferCurrent.newBuilder().setSourceCurrent(false).setPermissionCurrent(true).build(),
            RuntimeEnhancementTargetTransferCurrent.newBuilder().setSourceCurrent(true).setPermissionCurrent(false).build())) {
            val entry = f.withCurrent(current)
            check(f.identity(entry) && !f.strict(entry))
            check(runCatching { fair20LearningPageCurrentness(entry, LEARNING_NOW) }.isFailure)
        }
    }

    @Test fun expiredOrIncompleteLearningEntryCannotWaitOrReceiveLateCredit() {
        val f = learningPageFixture()
        for (entry in listOf(f.entry.toBuilder().setValidUntilUnixMs(LEARNING_NOW).build(),
            f.entry.toBuilder().setTransfer(f.entry.transfer.toBuilder().setValidUntilUnixMs(LEARNING_NOW)).build(),
            f.entry.toBuilder().setObservedAtUnixMs(0).build(), f.entry.toBuilder().clearTransfer().build())) {
            check(runCatching { fair20LearningPageCurrentness(entry, LEARNING_NOW) }.isFailure)
        }
        check(fair20LearningPageCurrentness(f.entry, LEARNING_NOW))
        check(runCatching { fair20LearningPageCurrentness(f.entry, f.entry.validUntilUnixMs) }.isFailure)
    }

    @Test fun everyOriginalLearningSourceIdentityStillRejectsBeforeCurrentnessCredit() {
        val f = learningPageFixture(); val s = f.entry.source
        val wrongSources = listOf(s.toBuilder().setRecordSha256("different").build(), s.toBuilder().setScopeSha256("different").build(),
            s.toBuilder().setConfigurationRevision("different").build(), s.toBuilder().setCatalogIdentitySha256("different").build(),
            s.toBuilder().setRuleSpace("different").build(), s.toBuilder().setBindingOrdinal(s.bindingOrdinal+1).build(),
            s.toBuilder().setRuleFingerprint("different").build(), s.toBuilder().setOriginalAdapter("different").build(),
            s.toBuilder().setPublication(s.publication.toBuilder().setOwnerEpoch("different")).build(),
            s.toBuilder().setPublication(s.publication.toBuilder().setArtifactSha256("different")).build(),
            s.toBuilder().setPublication(s.publication.toBuilder().setNativeEpoch(s.publication.nativeEpoch+1)).build(),
            s.toBuilder().setPublication(s.publication.toBuilder().setRuleRevision("different")).build(),
            s.toBuilder().setPublication(s.publication.toBuilder().setProxyRevision("different")).build(),
            s.toBuilder().setNetworkContextId("different").build(), s.toBuilder().setDnsContextId("different").build())
        val wrongEntries = listOf(f.entry.toBuilder().setRecordId("different").build())+
            wrongSources.map { f.entry.toBuilder().setSource(it).build() }
        check(wrongEntries.size == 16)
        for (entry in wrongEntries) {
            check(!f.identity(entry))
            check(runCatching { f.strict(entry) }.isFailure) { "old strict identity guard changed" }
            check(runCatching { check(f.identity(entry)); fair20LearningPageCurrentness(entry, LEARNING_NOW) }.isFailure)
        }
    }

    private data class LearningPageFixture(val entry: RuntimeEnhancementTargetCacheEntry, val slot: EnhancementGrantSlot,
        val review: EnhancementGrantReview, val choices: ReadEnhancementGrantChoicesResponse, val rule: EnhancementGrantRuleChoice,
        val source: RouteAuthoritySource, val config: RuntimeConfigResponse, val dns: AndroidDNSCaptureSource,
        val status: ScopedEnhancementExecutionStatus) {
        fun identity(e: RuntimeEnhancementTargetCacheEntry) = AndroidScopedPublicLearningInstrumentedTest().sourceIdentityMatches(
            e, slot, review, choices, rule, source, config, dns, status, "Review")
        fun strict(e: RuntimeEnhancementTargetCacheEntry) = AndroidScopedPublicLearningInstrumentedTest().sourceMatches(
            e, slot, review, choices, rule, source, config, dns, status, "Review")
        fun withCurrent(current: RuntimeEnhancementTargetTransferCurrent) = entry.toBuilder().setTransfer(entry.transfer.toBuilder().setCurrent(current)).build()
    }

    private fun learningPageFixture(): LearningPageFixture {
        val owner = "rm1:"+"a".repeat(32)+":1"
        val artifact = "sha256:"+"b".repeat(64)
        val rule = EnhancementGrantRuleChoice.newBuilder().setRuleSpace("imported_rule").setBindingOrdinal(7)
            .setRuleFingerprint("sha256:"+"c".repeat(64)).setOriginalAdapter("Review").build()
        val source = RouteAuthoritySource.newBuilder().setProfileId("synthetic-profile").setOwnerEpoch(owner).setArtifactSha256(artifact).build()
        val config = RuntimeConfigResponse.newBuilder().setConfigurationRevision("sha256:"+"d".repeat(64)).build()
        val slot = EnhancementGrantSlot.newBuilder().setDesiredState("active").setRevision(1).setSlotRevision("slot-1")
            .setRecord(EnhancementGrantRecord.newBuilder().setRecordId("synthetic-record").setRevision(1).setIdentitySha256("sha256:"+"e".repeat(64))).build()
        val review = EnhancementGrantReview.newBuilder().setScopeSha256("sha256:"+"f".repeat(64)).build()
        val choices = ReadEnhancementGrantChoicesResponse.newBuilder().setCatalogIdentitySha256("sha256:"+"1".repeat(64)).build()
        val dns = AndroidDNSCaptureSource("2".repeat(32), owner, artifact, 1, 1, 1, "dns-network-v1:1:1", "dns-network-v1:1:1:dns:1")
        val status = ScopedEnhancementExecutionStatus.newBuilder().setInstalled(true).setCurrent(true).setScopeCount(1)
            .setOwnerEpoch(owner).setLoadedArtifactSha256(artifact).setNativeEpoch(42).setRuleRevision("sha256:"+"3".repeat(64))
            .setProxyRevision("sha256:"+"4".repeat(64)).setNetworkContextId("network:"+"5".repeat(32)).build()
        val entrySource = RuntimeEnhancementTargetCacheSource.newBuilder().setRecordSha256(slot.record.identitySha256).setScopeSha256(review.scopeSha256)
            .setConfigurationRevision(config.configurationRevision).setCatalogIdentitySha256(choices.catalogIdentitySha256)
            .setRuleSpace(rule.ruleSpace).setBindingOrdinal(rule.bindingOrdinal).setRuleFingerprint(rule.ruleFingerprint).setOriginalAdapter("Review")
            .setNetworkContextId(status.networkContextId).setDnsContextId(dns.dnsContextID)
            .setPublication(RuntimeEnhancementTargetCachePublication.newBuilder().setOwnerEpoch(owner).setArtifactSha256(artifact)
                .setNativeEpoch(status.nativeEpoch).setRuleRevision(status.ruleRevision).setProxyRevision(status.proxyRevision)).build()
        val entry = RuntimeEnhancementTargetCacheEntry.newBuilder().setRecordId(slot.record.recordId).setSource(entrySource)
            .setObservedAtUnixMs(LEARNING_NOW-1).setValidUntilUnixMs(LEARNING_NOW+1_000)
            .setTransfer(RuntimeEnhancementTargetTransferEvidence.newBuilder().setValidUntilUnixMs(LEARNING_NOW+1_000)
                .setCurrent(RuntimeEnhancementTargetTransferCurrent.newBuilder().setSourceCurrent(true).setPermissionCurrent(true))
                .addAdoptions(RuntimeEnhancementTargetTransferAdoption.newBuilder().setAttemptId("synthetic-terminal")
                    .setStage("transport_closed").setUploadBytes(1).setDownloadBytes(1))).build()
        return LearningPageFixture(entry, slot, review, choices, rule, source, config, dns, status)
    }

    @Test fun frozenScheduleKeepsFormalDenominatorsSeparateFromSmoke() {
        val all = AndroidScopedAuthorityFair20Schedule.schedule("0123456789abcdef")
        val full = all.flatMap { it.cells.values.flatten() }
        check(all.size == 60 && full.size == 480 && full.map { it.requestID }.toSet().size == 480)
        check(full.groupingBy { listOf(it.scenario, it.arm, it.phase, it.target) }.eachCount().values.toSet() == setOf(20))
        val smoke = all.filter { it.block == 1 }.flatMap { it.cells.values.flatten() }
        check(smoke.size == 24 && smoke.groupingBy { listOf(it.scenario, it.arm, it.phase, it.target) }.eachCount().values.toSet() == setOf(1))
        check(all.map { it.pairID }.toSet().size == 60 && all.all { it.armOrder.toSet() == AndroidScopedAuthorityFair20Schedule.arms.toSet() })
    }

    @Test fun localReservedAndDocumentationAddressesCannotBecomePositiveTargets() {
        for (value in listOf("127.0.0.1", "10.101.4.134", "192.168.0.233", "172.19.0.1", "169.254.1.2", "198.18.0.4", "198.51.100.20", "203.0.113.4", "100.64.0.1", "0.0.0.0", "224.0.0.1")) {
            check(runCatching { AndroidScopedAuthorityFair20Fixture.nonlocalIPv4(value) }.isFailure) { "local protection was bypassed for $value" }
        }
        check(AndroidScopedAuthorityFair20Fixture.nonlocalIPv4("93.184.216.34").hostAddress == "93.184.216.34")
    }

    @Test fun receiptJoinRejectsReplayMissingBodyNonceAndWrongProxySocket() {
        for (proxy in listOf(false, true)) {
            val good = fixture(proxy)
            check(AndroidScopedAuthorityFair20Receipts.verify(PAIR, HASH, listOf(good.first), good.second.toString().toByteArray(), DIRECT_IP)
                .getInt("unique_completed_request_joins") == 1)
            for (bad in listOf("missing_origin", "duplicate_origin", "wrong_body_hash", "wrong_nonce", "duplicate_client") + if (proxy) listOf("wrong_proxy_socket") else emptyList()) {
                val (arm, bundle) = fixture(proxy)
                when (bad) {
                    "missing_origin" -> bundle.put("source_receipts", JSONArray())
                    "duplicate_origin" -> bundle.getJSONArray("source_receipts").put(JSONObject(bundle.getJSONArray("source_receipts").getJSONObject(0).toString()))
                    "wrong_body_hash" -> bundle.getJSONArray("source_receipts").getJSONObject(0).put("body_sha256", "f".repeat(64))
                    "wrong_nonce" -> arm.getJSONArray("rows").getJSONObject(0).getJSONObject("server_response").put("request_id", "req-"+"b".repeat(32))
                    "duplicate_client" -> arm.getJSONArray("rows").put(JSONObject(arm.getJSONArray("rows").getJSONObject(0).toString()))
                    "wrong_proxy_socket" -> bundle.getJSONArray("proxy_receipts").getJSONObject(0).put("outbound_remote", "127.0.0.1:9999")
                }
                check(runCatching { AndroidScopedAuthorityFair20Receipts.verify(PAIR, HASH, listOf(arm), bundle.toString().toByteArray(), DIRECT_IP) }.isFailure) { "negative report control accepted: $bad" }
            }
        }
    }

    @Test fun directSourceMustUseTheFrozenNonlocalEndpointEvenWhenBodyCopiesAgree() {
        for (endpoint in listOf("127.0.0.1:8445", "192.168.0.233:8445", "$DIRECT_IP:8444", "93.184.216.35:8445")) {
            val (arm, bundle) = fixture(false)
            val row = arm.getJSONArray("rows").getJSONObject(0)
            val response = row.getJSONObject("server_response").put("observed_local", endpoint)
            replaceBody(row, bundle.getJSONArray("source_receipts").getJSONObject(0), response)
            check(runCatching { AndroidScopedAuthorityFair20Receipts.verify(PAIR, HASH, listOf(arm), bundle.toString().toByteArray(), DIRECT_IP) }.isFailure) {
                "independently consistent response escaped the frozen direct endpoint: $endpoint"
            }
        }
    }

    @Test fun calibrationDenialRequiresExact502ConnectionAndZeroUpstreamReceipt() {
        val good = deniedCalibration()
        check(AndroidScopedAuthorityFair20Receipts.verify(PAIR, HASH, listOf(good.first), good.second.toString().toByteArray(), DIRECT_IP)
            .getInt("unique_completed_request_joins") == 0)
        for (bad in listOf("wrong_connection", "missing_connection", "malformed_connection", "wrong_status", "wrong_outcome", "upstream_local", "upstream_remote", "malformed_client", "wrong_authority", "duplicate_denial")) {
            val (arm, bundle) = deniedCalibration()
            val row = arm.getJSONArray("calibration_rows").getJSONObject(0)
            val receipt = bundle.getJSONArray("proxy_receipts").getJSONObject(0)
            when (bad) {
                "wrong_connection" -> receipt.put("connection_id", "d".repeat(32))
                "missing_connection" -> row.remove("proxy_connection_id")
                "malformed_connection" -> { row.put("proxy_connection_id", "owned-denial-1"); receipt.put("connection_id", "owned-denial-1") }
                "wrong_status" -> row.put("connect_status", 503)
                "wrong_outcome" -> receipt.put("outcome", "backend_connect_failed")
                "upstream_local" -> receipt.put("outbound_local", "127.0.0.1:4567")
                "upstream_remote" -> receipt.put("outbound_remote", "$DIRECT_IP:8443")
                "malformed_client" -> receipt.put("observed_client", "93.184.216.35:0")
                "wrong_authority" -> receipt.put("authority", "beta.calibration.$PAIR.targetlab.test:8445")
                "duplicate_denial" -> bundle.getJSONArray("proxy_receipts").put(JSONObject(receipt.toString()))
            }
            check(runCatching { AndroidScopedAuthorityFair20Receipts.verify(PAIR, HASH, listOf(arm), bundle.toString().toByteArray(), DIRECT_IP) }.isFailure) {
                "uncorrelated calibration rejection accepted: $bad"
            }
        }
    }

    @Test fun nativeHealthRejectsForgedIdentityBodyAndProxySocket() {
        val good = healthReceipts()
        AndroidScopedAuthorityFair20Receipts.verifyHealth(PAIR, HEALTH_AUTHORITY, DIRECT_IP, good.first, good.second)
        for (bad in listOf("wrong_run", "wrong_target", "wrong_scope", "invalid_nonce", "wrong_payload", "wrong_body_hash", "wrong_method",
            "wrong_direct_endpoint", "wrong_proxy_socket", "missing_proxy", "duplicate_health", "direct_claim_has_connection")) {
            val (origins, proxies) = healthReceipts()
            val receipt = origins.first()
            val response = receipt.getJSONObject("response")
            when (bad) {
                "wrong_run" -> response.put("run_id", "fedcba9876543210")
                "wrong_target" -> response.put("target", "alpha")
                "wrong_scope" -> response.put("scope", "business")
                "invalid_nonce" -> response.put("request_id", "health-not-a-source-nonce")
                "wrong_payload" -> response.put("payload", "partial health response")
                "wrong_body_hash" -> receipt.put("body_sha256", "f".repeat(64))
                "wrong_method" -> receipt.put("method", "POST")
                "wrong_direct_endpoint" -> response.put("observed_local", "127.0.0.1:8443")
                "wrong_proxy_socket" -> proxies.single().put("outbound_remote", "127.0.0.1:9999")
                "missing_proxy" -> proxies.clear()
                "duplicate_health" -> origins.add(JSONObject(receipt.toString()))
                "direct_claim_has_connection" -> response.put("connection_id", "b".repeat(32))
            }
            if (bad in setOf("wrong_run", "wrong_target", "invalid_nonce")) {
                response.put("payload", ("netpilot-targetlab-v1:${response.getString("run_id")}:${response.getString("target")}:${response.getString("request_id")}\n").repeat(64))
            }
            if (bad != "wrong_body_hash") {
                response.put("payload_sha256", targetLabSHA256(response.getString("payload").toByteArray()))
                val body = goResponseBody(response)
                receipt.put("body_bytes", body.size).put("body_sha256", targetLabSHA256(body))
            }
            check(runCatching { AndroidScopedAuthorityFair20Receipts.verifyHealth(PAIR, HEALTH_AUTHORITY, DIRECT_IP, origins, proxies) }.isFailure) {
                "forged native health accepted: $bad"
            }
        }
    }

    @Test fun originalCausalHealthSnapshotsAcceptPeerWallClockSkewAndPreserveEarlierArmReceipts() {
        for (time in listOf("1990-01-01T00:00:00Z", "2050-01-01T00:00:00Z")) {
            val owned = causalHealthFixture(time)
            val result = verifyCausal(owned)
            val receipts = result.getJSONArray("source_receipts")
            check(receipts.length() == 2 && (0 until receipts.length()).all { receipts.getJSONObject(it).getString("time") == time })
            check(result.getBoolean("both_native_health_paths_verified") && result.getLong("verified_before_elapsed_ms") >= 0)
            check(result.getString("awaiting_checkpoint_sha256") == owned.envelope.getJSONObject("causal_health").getString("awaiting_checkpoint_sha256"))
            // A previous arm's ordinary request remains in the original snapshot.
            check(owned.envelope.getJSONArray("source_receipts").length() == 3)
        }
    }

    @Test fun causalHealthRejectsDirtyBaselineCheckpointSessionMismatchAndBusinessBeforeAck() {
        for (bad in listOf("dirty_baseline", "snapshot_replaced", "wrong_arm", "wrong_checkpoint_hash", "another_session", "business_started", "business_already_at_origin", "extra_health")) {
            val owned = causalHealthFixture("2050-01-01T00:00:00Z")
            val proof = owned.envelope.getJSONObject("causal_health")
            fun decoded(name: String) = JSONObject(Base64.decode(proof.getString(name+"_base64"), Base64.NO_WRAP).toString(Charsets.UTF_8))
            when (bad) {
                "dirty_baseline" -> seal(proof, "baseline_snapshot", decoded("baseline_snapshot").put("source_receipts", JSONArray().put(owned.envelope.getJSONArray("source_receipts").getJSONObject(0))))
                "snapshot_replaced" -> {
                    val after = decoded("pre_business_snapshot")
                    after.getJSONArray("source_receipts").getJSONObject(0).put("method", "HEAD")
                    seal(proof, "pre_business_snapshot", after)
                }
                "wrong_arm" -> seal(proof, "awaiting_checkpoint", decoded("awaiting_checkpoint").put("run_id", "f".repeat(16)))
                "another_session" -> owned.current.put("actual_session_base64", "another-real-session")
                "business_started" -> {
                    val awaiting = decoded("awaiting_checkpoint")
                    awaiting.getJSONArray("rows").getJSONObject(0).put("outcome", "complete").put("complete", true)
                    seal(proof, "awaiting_checkpoint", awaiting)
                }
                "business_already_at_origin", "extra_health" -> {
                    val after = decoded("pre_business_snapshot")
                    val rows = after.getJSONArray("source_receipts")
                    val extra = JSONObject(rows.getJSONObject(if (bad == "extra_health") 1 else 0).toString())
                    extra.getJSONObject("response").put("request_id", if (bad == "extra_health") "health-"+"f".repeat(32) else BUSINESS_ID)
                    rows.put(extra); owned.envelope.put("source_receipts", JSONArray(rows.toString()))
                    seal(proof, "pre_business_snapshot", after)
                }
            }
            val hash = if (bad == "wrong_checkpoint_hash") "f".repeat(64) else proof.getString("awaiting_checkpoint_sha256")
            check(runCatching { verifyCausal(owned, hash) }.isFailure) { "uncorrelated native health accepted: $bad" }
        }
    }

    @Test fun finalHealthJoinRequiresOriginalPreBusinessRowsAndLocalMonotonicOrder() {
        for (bad in listOf("none", "changed_original_time", "business_before_validation")) {
            val owned = causalHealthFixture("2050-01-01T00:00:00Z")
            val verified = verifyCausal(owned)
            val (arm, bundle) = fixture(false)
            arm.put("arm", "native_fallback").put("native_health_authority", HEALTH_AUTHORITY).put("native_health_before_business", verified)
            arm.getJSONArray("rows").getJSONObject(0).put("started_elapsed_ms", verified.getLong("verified_before_elapsed_ms")+1)
            val health = verified.getJSONArray("source_receipts")
            for (i in 0 until health.length()) bundle.getJSONArray("source_receipts").put(JSONObject(health.getJSONObject(i).toString()))
            bundle.put("proxy_receipts", JSONArray(owned.envelope.getJSONArray("proxy_receipts").toString()))
            if (bad == "changed_original_time") bundle.getJSONArray("source_receipts").getJSONObject(1).put("time", "2051-01-01T00:00:00Z")
            if (bad == "business_before_validation") arm.getJSONArray("rows").getJSONObject(0).put("started_elapsed_ms", verified.getLong("verified_before_elapsed_ms")-1)
            val accepted = runCatching { AndroidScopedAuthorityFair20Receipts.verify(PAIR, HASH, listOf(arm), bundle.toString().toByteArray(), DIRECT_IP) }.isSuccess
            check(accepted == (bad == "none")) { "incorrect final causal health join: $bad" }
        }
    }

    @Test fun finalHealthKeepsExactPrefixAndValidatesEveryLaterNativeRecheck() {
        for (bad in listOf("none", "original_missing", "original_reordered", "later_duplicate_nonce", "later_wrong_run", "later_wrong_target",
            "later_wrong_scope", "later_invalid_nonce", "later_wrong_payload", "later_wrong_body_hash", "later_GET",
            "later_direct_endpoint", "later_proxy_socket", "later_proxy_missing", "later_proxy_duplicate")) {
            val owned = causalHealthFixture("2050-01-01T00:00:00Z")
            val verified = verifyCausal(owned)
            val immutableProof = verified.toString()
            val (arm, bundle) = fixture(false)
            arm.put("arm", "native_fallback").put("native_health_authority", HEALTH_AUTHORITY).put("native_health_before_business", verified)
            arm.getJSONArray("rows").getJSONObject(0).put("started_elapsed_ms", verified.getLong("verified_before_elapsed_ms")+1)
            val origins = bundle.getJSONArray("source_receipts")
            val original = verified.getJSONArray("source_receipts")
            for (i in 0 until original.length()) origins.put(JSONObject(original.getJSONObject(i).toString()))
            val proxies = JSONArray(owned.envelope.getJSONArray("proxy_receipts").toString())
            bundle.put("proxy_receipts", proxies)
            val (later, laterProxies) = healthReceipts()
            for ((index, receipt) in later.withIndex()) {
                val response = receipt.getJSONObject("response")
                response.put("request_id", "health-"+(if (index == 0) "c" else "d").repeat(32))
                if (index == 1) response.put("connection_id", "f".repeat(32))
                response.put("payload", ("netpilot-targetlab-v1:$PAIR:health:${response.getString("request_id")}\n").repeat(64))
                response.put("payload_sha256", targetLabSHA256(response.getString("payload").toByteArray()))
                val body = goResponseBody(response)
                receipt.put("method", "HEAD").put("time", "2051-01-01T00:00:00Z")
                    .put("body_bytes", body.size).put("body_sha256", targetLabSHA256(body))
                origins.put(receipt)
            }
            laterProxies.single().put("connection_id", "f".repeat(32))
            proxies.put(laterProxies.single())
            val receipt = later.last()
            val response = receipt.getJSONObject("response")
            when (bad) {
                "original_missing" -> origins.remove(1)
                "original_reordered" -> { val first = origins.getJSONObject(1); origins.put(1, origins.getJSONObject(2)); origins.put(2, first) }
                "later_duplicate_nonce" -> response.put("request_id", later.first().getJSONObject("response").getString("request_id"))
                "later_wrong_run" -> response.put("run_id", "fedcba9876543210")
                "later_wrong_target" -> response.put("target", "alpha")
                "later_wrong_scope" -> response.put("scope", "business")
                "later_invalid_nonce" -> response.put("request_id", "health-not-a-source-nonce")
                "later_wrong_payload" -> response.put("payload", "partial later health response")
                "later_GET" -> receipt.put("method", "GET")
                "later_direct_endpoint" -> later.first().getJSONObject("response").put("observed_local", "127.0.0.1:8443")
                "later_proxy_socket" -> laterProxies.single().put("outbound_remote", "127.0.0.1:9999")
                "later_proxy_missing" -> proxies.remove(proxies.length()-1)
                "later_proxy_duplicate" -> proxies.put(JSONObject(laterProxies.single().toString()))
            }
            if (bad in setOf("later_duplicate_nonce", "later_wrong_run", "later_wrong_target", "later_invalid_nonce")) {
                response.put("payload", ("netpilot-targetlab-v1:${response.getString("run_id")}:${response.getString("target")}:${response.getString("request_id")}\n").repeat(64))
            }
            for (row in later) {
                val value = row.getJSONObject("response")
                value.put("payload_sha256", targetLabSHA256(value.getString("payload").toByteArray()))
                val body = goResponseBody(value)
                row.put("body_bytes", body.size).put("body_sha256", targetLabSHA256(body))
            }
            if (bad == "later_wrong_body_hash") receipt.put("body_sha256", "f".repeat(64))
            val result = runCatching { AndroidScopedAuthorityFair20Receipts.verify(PAIR, HASH, listOf(arm), bundle.toString().toByteArray(), DIRECT_IP) }
            check(result.isSuccess == (bad == "none")) { "incorrect final native recheck validation: $bad" }
            check(verified.toString() == immutableProof) { "final join rewrote original pre-business proof" }
            if (bad == "none") check(result.getOrThrow().getInt("origin_receipts") == 5 && result.getOrThrow().getInt("proxy_receipts") == 2)
        }
    }

    private data class CausalHealthFixture(val envelope: JSONObject, val current: JSONObject, val run: String)

    private fun causalHealthFixture(time: String): CausalHealthFixture {
        val run = targetLabSHA256("$GLOBAL/$PAIR/native_fallback".toByteArray()).take(16)
        val (health, proxy) = healthReceipts()
        health.forEach { it.put("time", time) }
        val previousBusiness = fixture(false).second.getJSONArray("source_receipts").getJSONObject(0)
        val origins = JSONArray().put(previousBusiness); health.forEach { origins.put(it) }
        val envelope = JSONObject().put("schema_version", 1).put("pair_id", PAIR).put("arm_run_id", run).put("manifest_sha256", HASH)
            .put("source_receipts", origins).put("proxy_receipts", JSONArray(proxy))
        fun snapshot(name: String, sources: JSONArray, proxies: JSONArray) = JSONObject().put("schema_version", 1).put("pair_id", PAIR)
            .put("manifest_sha256", HASH).put("snapshot_name", name).put("source_receipts", sources).put("proxy_receipts", proxies)
            .put("resources", JSONObject().put("close_requested", false).put("close_completed", false).put("active_connections", 0))
        val awaiting = JSONObject().put("run_id", run).put("global_run_id", GLOBAL).put("pair_id", PAIR).put("arm", "native_fallback")
            .put("manifest_sha256", HASH).put("checkpoint", "awaiting_owned_native_health_receipt_snapshot_before_business")
            .put("rows", JSONArray().put(JSONObject().put("request_id", BUSINESS_ID).put("outcome", "not_started").put("complete", false)))
        for (key in listOf("fixture_profile_id", "fixture_content_sha256", "actual_session_base64", "actual_artifact_base64", "actual_source_base64")) awaiting.put(key, "original-$key")
        val proof = JSONObject().put("schema_version", 1).put("producer_process", JSONObject().put("pid", 31).put("start_ticks", 41).put("boot_id", "original-peer-boot"))
        seal(proof, "baseline_snapshot", snapshot("baseline-$PAIR", JSONArray(), JSONArray()))
        seal(proof, "pre_business_snapshot", snapshot("health-$run-1", JSONArray(origins.toString()), JSONArray(proxy)))
        seal(proof, "awaiting_checkpoint", awaiting)
        return CausalHealthFixture(envelope.put("causal_health", proof), JSONObject(awaiting.toString()), run)
    }

    private fun seal(proof: JSONObject, name: String, original: JSONObject) {
        val raw = original.toString().toByteArray(Charsets.UTF_8)
        proof.put(name+"_base64", Base64.encodeToString(raw, Base64.NO_WRAP)).put(name+"_sha256", targetLabSHA256(raw))
    }

    private fun verifyCausal(owned: CausalHealthFixture, checkpointSHA256: String = owned.envelope.getJSONObject("causal_health").getString("awaiting_checkpoint_sha256")) =
        AndroidScopedAuthorityFair20Receipts.verifyCausalHealth(owned.envelope, GLOBAL, PAIR, owned.run, HASH, checkpointSHA256,
            owned.current, DIRECT_IP, HEALTH_AUTHORITY, DIRECT_IP)

    private fun fixture(proxy: Boolean): Pair<JSONObject, JSONObject> {
        val id = "req-"+"a".repeat(32)
        val payload = ("netpilot-targetlab-v1:$PAIR:beta:$id\n").repeat(64)
        val response = JSONObject().put("run_id", PAIR).put("request_id", id).put("target", "beta").put("scope", "business")
            .put("egress", if (proxy) "CONTROLLED_PROXY" else "DIRECT").put("observed_peer", "127.0.0.1:4567")
            .put("observed_local", if (proxy) "127.0.0.1:8444" else "$DIRECT_IP:8445").put("payload", payload).put("payload_sha256", targetLabSHA256(payload.toByteArray()))
        if (proxy) response.put("connection_id", "c".repeat(32))
        val body = goResponseBody(response)
        val row = JSONObject().put("request_id", id).put("target", "beta").put("scope", "business").put("authority", "beta.business.$PAIR.targetlab.test:8445")
            .put("complete", true).put("outcome", "complete").put("server_response", JSONObject(response.toString()))
            .put("body_base64", Base64.encodeToString(body, Base64.NO_WRAP)).put("body_sha256", targetLabSHA256(body))
            .put("content_length", body.size).put("response_eof", true)
        val origin = JSONObject().put("response", JSONObject(response.toString())).put("method", "GET").put("body_bytes", body.size).put("body_sha256", targetLabSHA256(body))
        val proxies = JSONArray()
        if (proxy) proxies.put(JSONObject().put("connection_id", "c".repeat(32)).put("authority", row.getString("authority"))
            .put("scope", "business").put("outcome", "connected").put("observed_client", "10.101.220.21:3456")
            .put("outbound_local", "127.0.0.1:4567").put("outbound_remote", "127.0.0.1:8444"))
        val arm = JSONObject().put("arm", "original_yaml").put("calibration_rows", JSONArray()).put("rows", JSONArray().put(row))
        return arm to JSONObject().put("schema_version", 1).put("pair_id", PAIR).put("manifest_sha256", HASH)
            .put("source_receipts", JSONArray().put(origin)).put("proxy_receipts", proxies)
    }

    private fun replaceBody(row: JSONObject, origin: JSONObject, response: JSONObject) {
        val body = goResponseBody(response)
        row.put("server_response", JSONObject(response.toString())).put("body_base64", Base64.encodeToString(body, Base64.NO_WRAP))
            .put("body_sha256", targetLabSHA256(body)).put("content_length", body.size)
        origin.put("response", JSONObject(response.toString())).put("body_bytes", body.size).put("body_sha256", targetLabSHA256(body))
    }

    private fun deniedCalibration(): Pair<JSONObject, JSONObject> {
        val authority = "alpha.calibration.$PAIR.targetlab.test:8443"
        val connection = "c".repeat(32)
        val client = "93.184.216.35:3456"
        val row = JSONObject().put("request_id", "cal-"+"a".repeat(32)).put("target", "alpha").put("scope", "calibration")
            .put("authority", authority).put("complete", false).put("outcome", "proxy_denied")
            .put("connect_status", 502).put("proxy_connection_id", connection).put("client_local_socket", client)
        val denial = JSONObject().put("connection_id", connection).put("authority", authority).put("scope", "calibration")
            .put("observed_client", client).put("outcome", "denied_before_connect")
        val arm = JSONObject().put("arm", "original_yaml").put("calibration_rows", JSONArray().put(row)).put("rows", JSONArray())
        val bundle = JSONObject().put("schema_version", 1).put("pair_id", PAIR).put("manifest_sha256", HASH)
            .put("source_receipts", JSONArray()).put("proxy_receipts", JSONArray().put(denial))
        return arm to bundle
    }

    private fun healthReceipts(): Pair<MutableList<JSONObject>, MutableList<JSONObject>> {
        val origins = mutableListOf<JSONObject>()
        val proxies = mutableListOf<JSONObject>()
        for (proxy in listOf(false, true)) {
            val id = "health-"+(if (proxy) "b" else "a").repeat(32)
            val payload = ("netpilot-targetlab-v1:$PAIR:health:$id\n").repeat(64)
            val response = JSONObject().put("run_id", PAIR).put("request_id", id).put("target", "health").put("scope", "health_check")
                .put("egress", if (proxy) "CONTROLLED_PROXY" else "DIRECT").put("observed_peer", if (proxy) "$DIRECT_IP:4567" else "93.184.216.35:3456")
                .put("observed_local", "$DIRECT_IP:8443").put("payload", payload).put("payload_sha256", targetLabSHA256(payload.toByteArray()))
            if (proxy) response.put("connection_id", "e".repeat(32))
            val body = goResponseBody(response)
            origins += JSONObject().put("response", response).put("method", if (proxy) "GET" else "HEAD")
                .put("time", java.time.Instant.ofEpochMilli(HEALTH_START+500).toString()).put("body_bytes", body.size).put("body_sha256", targetLabSHA256(body))
            if (proxy) proxies += JSONObject().put("connection_id", "e".repeat(32)).put("authority", HEALTH_AUTHORITY).put("scope", "business")
                .put("outcome", "connected").put("observed_client", "93.184.216.35:3457")
                .put("outbound_local", "$DIRECT_IP:4567").put("outbound_remote", "$DIRECT_IP:8443")
        }
        return origins to proxies
    }

    // targetlab.Response uses this declared Go struct order and no trailing LF.
    // JSONObject.toString() is deliberately not used as the source-body oracle.
    private fun goResponseBody(response: JSONObject): ByteArray {
        val keys = listOf("run_id", "request_id", "target", "scope", "egress")+
            (if (response.optString("connection_id").isEmpty()) emptyList() else listOf("connection_id"))+
            listOf("observed_peer", "observed_local", "payload", "payload_sha256")
        return keys.joinToString(prefix="{", postfix="}", separator=",") { key ->
            JSONObject.quote(key)+":"+JSONObject.quote(response.getString(key))
        }.toByteArray(Charsets.UTF_8)
    }

    private companion object {
        const val LEARNING_NOW = 1_800_000_000_000L
        const val PAIR = "0123456789abcdef"
        const val GLOBAL = "fedcba9876543210"
        const val BUSINESS_ID = "req-dddddddddddddddddddddddddddddddd"
        const val DIRECT_IP = "93.184.216.34"
        const val HEALTH_AUTHORITY = "health.business.$PAIR.targetlab.test:8443"
        const val HEALTH_START = 1_800_000_000_000L
        val HASH = "1".repeat(64)
    }
}
