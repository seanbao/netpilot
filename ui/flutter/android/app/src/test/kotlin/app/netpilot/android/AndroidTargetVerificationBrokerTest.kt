package app.netpilot.android

import app.netpilot.contract.v1.*
import java.io.IOException
import org.junit.Assert.*
import org.junit.Test

class AndroidTargetVerificationBrokerTest {
    @Test fun `explicit UDP verification modes send one native request and retain layer proof`() {
        val f = Fixture()
        val udp = f.begin.toBuilder().setTarget(f.begin.target.toBuilder().setProtocol("udp"))
        val handshake = udp.clone().setVerificationMode("quic_handshake")
        val http = RuntimeTargetVerificationHTTPContract.newBuilder().setPath("/verify")
            .setStatusCode(200).setBodySha256("a".repeat(64)).setBodyLimit(128)
        val h3 = udp.clone().setVerificationMode("http3").setHttpContract(http)
        for (begin in listOf(handshake, h3)) {
            val request = VerifyRuntimeTargetRequest.newBuilder().setBegin(begin).build()
            f.native.overrideReceipt = quicReceipt(begin.build())
            val response = f.broker.execute(request)
            val row = response.resultsList.single()
            assertEquals(begin.verificationMode, BoundedNativeJSON(f.native.lastBegin).objectValue().string("verification_mode"))
            assertEquals(begin.verificationMode, response.verificationMode)
            assertEquals("h3", row.negotiatedAlpn)
            assertEquals(23, row.quicHandshakeMs)
            assertEquals(listOf("returned_packet_connection", "verified") + if (begin.hasHttpContract()) listOf("verified") else emptyList(), row.layersList.map { it.outcome })
            assertEquals(begin.hasHttpContract(), row.bodyComplete)
            assertEquals(begin.httpContract.bodySha256, row.bodySha256)
            for (followup in listOf(VerifyRuntimeTargetRequest.newBuilder().setQuery(begin.ticket),
                VerifyRuntimeTargetRequest.newBuilder().setCancel(begin.ticket))) {
                assertEquals(response, f.broker.execute(followup.build()))
            }
        }
        assertEquals(2, f.native.begins)
        assertEquals(2, f.native.queries)
        assertEquals(2, f.native.cancels)
    }

    @Test fun `ordinary UDP cannot reach native verification`() {
        val f = Fixture()
        val udp = f.begin.toBuilder().setTarget(f.begin.target.toBuilder().setProtocol("udp"))
        val handshake = udp.clone().setVerificationMode("quic_handshake")
        val http = RuntimeTargetVerificationHTTPContract.newBuilder().setPath("/verify")
            .setStatusCode(200).setBodySha256("a".repeat(64)).setBodyLimit(128)
        val dns = udp.clone().setTarget(udp.target.toBuilder().setPort(53))
        for (begin in listOf(udp, dns, f.begin.toBuilder().setVerificationMode("quic_handshake"),
            udp.clone().setVerificationMode(""), handshake.clone().setHttpContract(http),
            udp.clone().setVerificationMode("http3"))) {
            val request = VerifyRuntimeTargetRequest.newBuilder().setBegin(begin).build()
            assertEquals(ErrorCode.ERROR_CODE_INVALID_ARGUMENT, assertThrows(AndroidControlV1OperationException::class.java) {
                f.broker.execute(request)
            }.code)
        }
        assertEquals(0, f.native.begins)
    }

    @Test fun `native QUIC proof fails closed on layer promotion and contract mismatch`() {
        val f = Fixture()
        val begin = f.begin.toBuilder().setTarget(f.begin.target.toBuilder().setProtocol("udp")).setVerificationMode("http3")
            .setHttpContract(RuntimeTargetVerificationHTTPContract.newBuilder().setPath("/verify")
                .setStatusCode(200).setBodySha256("a".repeat(64)).setBodyLimit(128)).build()
        val request = VerifyRuntimeTargetRequest.newBuilder().setBegin(begin).build()
        val raw = quicReceipt(begin)
        val failed = quicReceipt(begin, unsupported = true)
        for (invalid in listOf(
            raw.replace(""","verification_mode":"http3"""", ""),
            raw.replace("returned_packet_connection", "returned_connection"),
            raw.replace(""""quic_handshake","outcome":"verified"""", """"quic_handshake","outcome":"unknown""""),
            raw.replace(""""negotiated_alpn":"h3"""", """"negotiated_alpn":"h2""""),
            raw.replace(""""quic_handshake_ms":23""", """"quic_handshake_ms":0"""),
            raw.replace(""""body_sha256":"${"a".repeat(64)}"""", """"body_sha256":"${"b".repeat(64)}""""),
            failed.replace(""""body_complete":false""", """"body_complete":true"""),
            failed.replace(""""read_bytes":0""", """"read_bytes":10"""),
        )) {
            assertThrows(IllegalArgumentException::class.java) { AndroidTargetVerificationCodec.decode(request, invalid) }
        }
        val unsupported = AndroidTargetVerificationCodec.decode(request, failed).resultsList.single()
        assertEquals("udp_unsupported", unsupported.layersList.single().failure)
        assertFalse(unsupported.hasNegotiatedAlpn())
    }

    private fun quicReceipt(begin: RuntimeTargetVerificationBegin, unsupported: Boolean = false): String {
        val http = begin.hasHttpContract() && !unsupported
        val content = if (!http) "" else """,{"name":"http3","outcome":"verified"}"""
        val layers = if (unsupported) """{"name":"adapter","outcome":"failed","failure":"udp_unsupported"}"""
            else """{"name":"adapter","outcome":"returned_packet_connection"},{"name":"quic_handshake","outcome":"verified"}$content"""
        val quic = if (unsupported) "" else ""","negotiated_alpn":"h3","quic_handshake_ms":23,"certificate_sha256":"${"c".repeat(64)}""""
        val proof = if (!http) "" else ""","http_contract_id":"${AndroidTargetVerificationCodec.httpContractID(begin)}","http_status":200,"body_bytes":9,"body_sha256":"${begin.httpContract.bodySha256}""""
        val target = AndroidTargetVerificationCodec.targetJSON(begin.target)
        val row = """{"path":"DIRECT","target":$target,"layers":[$layers],"context_valid":true,"elapsed_ms":30,"read_bytes":${if (unsupported) 0 else 1432},"written_bytes":${if (unsupported) 0 else 2560},"body_complete":$http$quic$proof,"actual_adapter":"DIRECT","actual_chain":[]}"""
        return """{"ticket":${AndroidTargetVerificationCodec.ticketJSON(begin.ticket)},"profile_id":"${begin.profileId}","target":$target,"disposition":"completed","reason_code":"checks_finished","started_unix_ns":1800000000000000000,"ended_unix_ns":1800000000030000000,"manual_scope":"manual_target_no_app_identity","rule_fingerprint":"","original_adapter":"DIRECT","constraint_class":"","plan_identity_sha256":"","learning_scope_identity":"","learning_scope_epoch":0,"target_epoch":0,"dns_exchanges":0,"native_calls_pending":false,"results":[$row],"verification_mode":"${begin.verificationMode}"}"""
    }

    @Test fun `scoped comparison requires paired opaque refs and no legacy authority`() {
        val f = Fixture()
        val ticket = f.begin.ticket.toBuilder().clearRouteSnapshotSha256().clearRouteSnapshotGeneration().build()
        val begin = f.begin.toBuilder().setTicket(ticket).clearCandidateTags()
            .setScopedCaptureReference("native-prepared:fixture").setScopedSelectedCandidateReference("native-branch:selected").build()
        val request = VerifyRuntimeTargetRequest.newBuilder().setBegin(begin).build()
        AndroidTargetVerificationCodec.validateRequest(request)
        val json = BoundedNativeJSON(AndroidTargetVerificationCodec.beginJSON(begin)).objectValue()
        assertEquals(begin.scopedCaptureReference, json.string("scoped_capture_reference"))
        assertEquals(begin.scopedSelectedCandidateReference, json.string("scoped_selected_candidate_reference"))
        assertEquals("", json["ticket"].nativeObject().string("route_snapshot_sha256"))
        for (wrong in listOf(begin.toBuilder().clearScopedCaptureReference(), begin.toBuilder().clearScopedSelectedCandidateReference(),
            begin.toBuilder().setTicket(f.begin.ticket), begin.toBuilder().addCandidateTags("DIRECT"),
            begin.toBuilder().setUseRulePaths(true), begin.toBuilder().setFixedDestinationIp("8.8.8.8"))) {
            assertThrows(IllegalArgumentException::class.java) { AndroidTargetVerificationCodec.validateRequest(request.toBuilder().setBegin(wrong).build()) }
        }
        AndroidTargetVerificationCodec.validateRequest(VerifyRuntimeTargetRequest.newBuilder().setQuery(ticket).build())
        AndroidTargetVerificationCodec.validateRequest(VerifyRuntimeTargetRequest.newBuilder().setCancel(ticket).build())
        assertThrows(IllegalArgumentException::class.java) { AndroidTargetVerificationCodec.validateRequest(request.toBuilder()
            .setQuery(ticket.toBuilder().setRouteSnapshotGeneration(1)).build()) }
    }

    @Test fun `scoped receipt preserves opaque branch and actual leaf to root chain without name relabeling`() {
        val f = Fixture(); f.begin()
        val ticket = f.begin.ticket.toBuilder().clearRouteSnapshotSha256().clearRouteSnapshotGeneration().build()
        val begin = f.begin.toBuilder().setTicket(ticket).clearCandidateTags()
            .setScopedCaptureReference("native-prepared:fixture").setScopedSelectedCandidateReference("native-branch:selected").build()
        val request = VerifyRuntimeTargetRequest.newBuilder().setBegin(begin).build()
        val row = """{"path":"native-branch:selected","target":${AndroidTargetVerificationCodec.targetJSON(begin.target)},"layers":[{"name":"adapter","outcome":"returned_connection"}],"context_valid":true,"elapsed_ms":1,"read_bytes":0,"written_bytes":0,"body_complete":false,"actual_adapter":"Review","actual_chain":["leaf","Review"]}"""
        val raw = f.native.receipt().replace(AndroidTargetVerificationCodec.ticketJSON(f.begin.ticket), AndroidTargetVerificationCodec.ticketJSON(ticket))
            .replace("manual_target_no_app_identity", "manual_target_observed_native_context")
            .replace("\"results\":[]", "\"results\":[$row]")
            .dropLast(1) + """, "fixed_destination_ip":"8.8.8.8"}"""
        val receipt = AndroidTargetVerificationCodec.decode(request, raw)
        assertEquals("native-branch:selected", receipt.resultsList.single().path)
        assertEquals("Review", receipt.resultsList.single().actualAdapter)
        assertEquals("8.8.8.8", receipt.fixedDestinationIp)
        for (wrong in listOf(raw.replace("[\"leaf\",\"Review\"]", "[\"leaf\",\"Foreign\"]"),
            raw.replace("manual_target_observed_native_context", "manual_target_no_app_identity"))) {
            assertThrows(IllegalArgumentException::class.java) { AndroidTargetVerificationCodec.decode(request, wrong) }
        }
    }

    @Test fun `scoped rejection before admission remains unassociated and retains exact query ticket`() {
        val f = Fixture(); f.begin()
        val ticket = f.begin.ticket.toBuilder().clearRouteSnapshotSha256().clearRouteSnapshotGeneration().build()
        val begin = f.begin.toBuilder().setTicket(ticket).clearCandidateTags()
            .setScopedCaptureReference("native-prepared:fixture").setScopedSelectedCandidateReference("native-branch:selected").build()
        val request = VerifyRuntimeTargetRequest.newBuilder().setBegin(begin).build()
        val raw = f.native.receipt().replace(AndroidTargetVerificationCodec.ticketJSON(f.begin.ticket), AndroidTargetVerificationCodec.ticketJSON(ticket))
            .replace("\"disposition\":\"running\"", "\"disposition\":\"rejected\"")
            .replace("\"reason_code\":\"admitted\"", "\"reason_code\":\"source_revoked\"")
            .replace(Regex("\"started_unix_ns\":[0-9]+"), "\"started_unix_ns\":0")
        val receipt = AndroidTargetVerificationCodec.decode(request, raw)
        assertEquals("rejected", receipt.disposition)
        assertEquals(ticket, receipt.ticket)
        assertEquals("manual_target_no_app_identity", receipt.manualScope)
        assertThrows(IllegalArgumentException::class.java) { AndroidTargetVerificationCodec.decode(request,
            raw.replace("manual_target_no_app_identity", "manual_target_observed_native_context")) }
    }

    @Test fun `rule selection is explicit bounded and cannot include manual paths`() {
        val f = Fixture()
        val begin = f.begin.toBuilder().clearCandidateTags().setUseRulePaths(true).build()
        val request = VerifyRuntimeTargetRequest.newBuilder().setBegin(begin).build()
        AndroidTargetVerificationCodec.validateRequest(request)
        assertTrue(BoundedNativeJSON(AndroidTargetVerificationCodec.beginJSON(begin)).objectValue().boolean("use_rule_paths"))
        assertEquals(0, begin.candidateTagsCount)
        for (invalid in listOf(begin.toBuilder().addCandidateTags("DIRECT"), begin.toBuilder().setUseRulePaths(false))) {
            assertThrows(IllegalArgumentException::class.java) {
                AndroidTargetVerificationCodec.validateRequest(request.toBuilder().setBegin(invalid).build())
            }
        }
        f.begin()
        val raw = f.native.receipt().replace("\"results\":[]", "\"results\":[${f.row("adapter", "returned_connection")}]" )
        assertThrows(IllegalArgumentException::class.java) { AndroidTargetVerificationCodec.decode(request, raw) }
    }

    @Test fun `native comparison reference cannot promote running or single path checks`() {
        val f = Fixture(); f.begin()
        val query = VerifyRuntimeTargetRequest.newBuilder().setQuery(f.begin.ticket).build()
        val raw = f.native.receipt().dropLast(1) + """, "comparison_identity_sha256":"sha256:${"c".repeat(64)}"}"""
        assertThrows(IllegalArgumentException::class.java) { AndroidTargetVerificationCodec.decode(query, raw) }
        val malformed = raw.replace("sha256:${"c".repeat(64)}", "invented")
        assertThrows(IllegalArgumentException::class.java) { AndroidTargetVerificationCodec.decode(query, malformed) }
    }
    @Test fun `fixed address survives native encoding and response downgrade is rejected`() {
        val f = Fixture()
        val begin = f.begin.toBuilder().setFixedDestinationIp("8.8.8.8").build()
        val request = VerifyRuntimeTargetRequest.newBuilder().setBegin(begin).build()
        AndroidTargetVerificationCodec.validateRequest(request)
        val encoded = AndroidTargetVerificationCodec.beginJSON(begin)
        assertEquals("8.8.8.8", BoundedNativeJSON(encoded).objectValue().string("fixed_destination_ip"))
        f.begin()
        val normal = f.native.receipt()
        assertThrows(IllegalArgumentException::class.java) { AndroidTargetVerificationCodec.decode(request, normal) }
        val fixed = normal.dropLast(1) + """, "fixed_destination_ip":"8.8.8.8"}"""
        assertEquals("8.8.8.8", AndroidTargetVerificationCodec.decode(request, fixed).fixedDestinationIp)
        assertThrows(IllegalArgumentException::class.java) {
            AndroidTargetVerificationCodec.decode(request, fixed.replace("8.8.8.8", "1.1.1.1"))
        }
        for (value in listOf("resolver.example", "8.8.8.8%zone", "8.8.8.8\n", "http://8.8.8.8")) {
            assertThrows(IllegalArgumentException::class.java) {
                AndroidTargetVerificationCodec.validateRequest(request.toBuilder().setBegin(begin.toBuilder().setFixedDestinationIp(value)).build())
            }
        }
        f.native.throwAfterBegin = true
        val uncertain = f.broker.execute(request)
        assertEquals("unknown", uncertain.disposition)
        assertEquals("8.8.8.8", uncertain.fixedDestinationIp)
    }
    @Test fun `begin forwards one immutable native ticket and repeated query never begins`() {
        val f = Fixture()
        assertEquals("running", f.begin().disposition)
        repeat(3) { assertEquals("running", f.query().disposition) }
        assertEquals(1, f.native.begins)
        assertEquals(3, f.native.queries)
        assertEquals(f.begin.ticket, f.query().ticket)
        val raw = BoundedNativeJSON(f.native.lastBegin).objectValue()
        assertEquals("verify:one", raw["ticket"].nativeObject().string("verification_id"))
        assertEquals("example.com", raw["target"].nativeObject().string("value"))
        assertEquals(listOf("DIRECT"), raw.strings("candidate_tags", 8))
    }
    @Test fun `uncertain first native reply remains unknown then queries original receipt`() {
        val f = Fixture(); f.native.throwAfterBegin = true
        val uncertain = f.begin()
        assertEquals("unknown", uncertain.disposition)
        assertEquals(f.begin.ticket, uncertain.ticket)
        assertEquals("running", f.query().disposition)
        assertEquals(1, f.native.begins)
    }
    @Test fun `cancel before begin uses exact native tombstone without a Host queue`() {
        val f = Fixture()
        val cancelled = f.query(cancel = true)
        assertEquals("cancelled", cancelled.disposition)
        assertEquals("cancelled_before_admission", cancelled.reasonCode)
        assertFalse(cancelled.hasTarget())
        assertEquals("cancelled", f.begin().disposition)
        assertEquals(0, f.native.admitted)
        assertEquals(1, f.native.cancels)
    }
    @Test fun `unknown receipt never starts work and context is strictly a read`() {
        val f = Fixture()
        assertEquals("not_found", f.query().disposition)
        val request = VerifyRuntimeTargetRequest.newBuilder().setContext(RuntimeTargetVerificationContextRequest.newBuilder().setProfileId("profile-one")).build()
        assertEquals("ready", f.broker.execute(request).disposition)
        assertEquals(0, f.native.begins)
        assertEquals(0, f.native.cancels)
        f.contextAvailable = false
        val unavailable = f.broker.execute(request)
        assertEquals("unavailable", unavailable.disposition)
        assertFalse(unavailable.hasContext())
    }
    @Test fun `malformed input cannot reach native and budgets are fixed`() {
        val f = Fixture()
        val invalid = listOf(f.begin.toBuilder().setTimeoutMs(15001), f.begin.toBuilder().addCandidateTags("DIRECT"),
            f.begin.toBuilder().setTarget(f.begin.target.toBuilder().setProtocol("udp")),
            f.begin.toBuilder().setTicket(f.begin.ticket.toBuilder().setRouteSnapshotSha256("bad")),
            f.begin.toBuilder().setHttpContract(RuntimeTargetVerificationHTTPContract.newBuilder().setPath("/path?secret=x").setStatusCode(200).setBodySha256("a".repeat(64))))
        invalid.forEach { request ->
            assertThrows(AndroidControlV1OperationException::class.java) { f.broker.execute(VerifyRuntimeTargetRequest.newBuilder().setBegin(request).build()) }
        }
        assertEquals(0, f.native.begins)
    }
    @Test fun `receipt decoder rejects changed source duplicate JSON and fabricated HTTP success`() {
        val f = Fixture(); f.begin()
        val valid = f.native.receipt()
        for (wrong in listOf(valid.replace("\"route_snapshot_generation\":4", "\"route_snapshot_generation\":5"),
            valid.replace("\"disposition\":\"running\"", "\"disposition\":\"running\",\"disposition\":\"completed\""),
            valid.replace("\"results\":[]", "\"results\":[${f.row("adapter", "verified")}]"),
            valid.replace("\"results\":[]", "\"results\":[${f.row("http", "verified")}]"))) {
            f.native.overrideReceipt = wrong
            assertEquals("unknown", f.query().disposition)
        }
    }
    @Test fun `native cleanup pending is visible and cancellation does not assert terminal completion`() {
        val f = Fixture(); f.begin()
        f.native.overrideReceipt = f.native.receipt().replace("\"reason_code\":\"admitted\"", "\"reason_code\":\"cleanup_pending\"").replace("\"native_calls_pending\":false", "\"native_calls_pending\":true")
        val response = f.query()
        assertEquals("running", response.disposition)
        assertTrue(response.nativeCallsPending)
        assertEquals(0L, response.endedUnixNs)
    }
    @Test fun `GET contract carries no UI ID credentials or custom roots and hashes exact assertion`() {
        val f = Fixture()
        val http = RuntimeTargetVerificationHTTPContract.newBuilder().setPath("/health").setStatusCode(200).setBodySha256("a".repeat(64)).setBodyLimit(128).build()
        val request = f.begin.toBuilder().setHttpContract(http).build()
        AndroidTargetVerificationCodec.validateRequest(VerifyRuntimeTargetRequest.newBuilder().setBegin(request).build())
        val raw = BoundedNativeJSON(AndroidTargetVerificationCodec.beginJSON(request)).objectValue()["http_contract"].nativeObject()
        assertEquals(setOf("id", "path", "status_code", "body_sha256", "body_limit"), raw.keys)
        assertEquals("", raw.string("id"))
        assertEquals("db25f89811bcf7912754a8c985cd009b1ea24d3fcaf6450f11672adb6e68f20a", AndroidTargetVerificationCodec.httpContractID(request))
    }

    private class Fixture {
        val begin = RuntimeTargetVerificationBegin.newBuilder()
            .setTicket(RuntimeTargetVerificationTicket.newBuilder().setVerificationId("verify:one")
                .setSource(AndroidDNSCaptureTest.source().toProto()).setRouteSnapshotSha256("sha256:" + "d".repeat(64)).setRouteSnapshotGeneration(4))
            .setProfileId("profile-one").setTarget(RuntimeTargetIdentity.newBuilder().setKind("domain").setValue("example.com").setPort(443).setProtocol("tcp").setFamily("any"))
            .addCandidateTags("DIRECT").setTimeoutMs(4000).setDeadlineUnixMs(1800000004000).build()
        var contextAvailable = true
        val native = Native(begin)
        val broker = AndroidTargetVerificationBroker(native) { profile ->
            if (!contextAvailable) AndroidTargetVerificationContextRead(reasonCode = "source_changed") else AndroidTargetVerificationContextRead(RuntimeTargetVerificationContext.newBuilder().setProfileId(profile).setSource(begin.ticket.source)
                .setRouteSnapshotSha256(begin.ticket.routeSnapshotSha256).setRouteSnapshotGeneration(4).setValidUntilUnixMs(1800000060000).build(), "context_observed")
        }
        fun begin() = broker.execute(VerifyRuntimeTargetRequest.newBuilder().setBegin(begin).build())
        fun query(cancel: Boolean = false) = broker.execute(VerifyRuntimeTargetRequest.newBuilder().apply { if (cancel) setCancel(this@Fixture.begin.ticket) else setQuery(this@Fixture.begin.ticket) }.build())
        fun row(layer: String, outcome: String) = """{"path":"DIRECT","target":${AndroidTargetVerificationCodec.targetJSON(begin.target)},"layers":[{"name":"$layer","outcome":"$outcome"}],"context_valid":true,"elapsed_ms":1,"read_bytes":0,"written_bytes":0,"body_complete":false,"actual_adapter":"DIRECT","actual_chain":[]}"""
    }
    private class Native(private val begin: RuntimeTargetVerificationBegin) : AndroidNativeTargetVerificationPort {
        var begins = 0; var queries = 0; var cancels = 0; var admitted = 0
        var exists = false; var cancelled = false; var throwAfterBegin = false
        var lastBegin = ""; var overrideReceipt: String? = null
        override fun begin(encoded: String): String {
            begins++; lastBegin = encoded
            if (!cancelled) { admitted++; exists = true }
            if (throwAfterBegin) throw IOException("uncertain")
            return overrideReceipt ?: receipt()
        }
        override fun query(encoded: String): String { queries++; assertEquals(AndroidTargetVerificationCodec.ticketJSON(begin.ticket), encoded); return overrideReceipt ?: receipt() }
        override fun cancel(encoded: String): String { cancels++; assertEquals(AndroidTargetVerificationCodec.ticketJSON(begin.ticket), encoded); cancelled = true; return overrideReceipt ?: receipt() }
        fun receipt(): String {
            val profile = if (cancelled || !exists) "" else begin.profileId
            val target = if (cancelled || !exists) RuntimeTargetIdentity.getDefaultInstance() else begin.target
            val status = if (cancelled) "cancelled" else if (exists) "running" else "not_found"
            val reason = if (cancelled) "cancelled_before_admission" else if (exists) "admitted" else "receipt_unavailable"
            return """{"ticket":${AndroidTargetVerificationCodec.ticketJSON(begin.ticket)},"profile_id":"$profile","target":${AndroidTargetVerificationCodec.targetJSON(target)},"disposition":"$status","reason_code":"$reason","started_unix_ns":${if (exists || cancelled) 1800000000000000000 else 0},"ended_unix_ns":${if (cancelled) 1800000000000000001 else 0},"manual_scope":"manual_target_no_app_identity","rule_fingerprint":"","original_adapter":"","constraint_class":"","plan_identity_sha256":"","learning_scope_identity":"","learning_scope_epoch":0,"target_epoch":0,"dns_exchanges":0,"native_calls_pending":false,"results":[]}"""
        }
    }
}
