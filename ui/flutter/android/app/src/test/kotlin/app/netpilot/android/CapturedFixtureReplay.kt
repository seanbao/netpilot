package app.netpilot.android

import app.netpilot.contract.v1.ExecuteRequest
import app.netpilot.contract.v1.RequestEnvelope
import app.netpilot.contract.v1.ResponseEnvelope
import app.netpilot.contract.v1.SchemaMetadata
import java.io.ByteArrayOutputStream
import java.io.File
import java.io.InputStream
import java.security.MessageDigest
import org.json.JSONObject

/** Test-only historical body replay for the explicitly reviewed descriptor chain:
 * ccf9 -> 4d5b profile settings -> d52e status counts -> P11 3080 diagnostics
 * -> 6157 8c15 recovery proofs.
 * P11 changes TWO definitions inside the derived-body closure (166 messages,
 * 20 enums): RuntimeTargetEvent gains string fields58/59/60 and ordinary
 * metadata gains string fields10/11/12. Every existing field descriptor and
 * enum is unchanged. These six absent facts stay empty/unknown in old bodies;
 * this adapter never fills them from current configuration, rules or a hash.
 * The 3080 -> 8c15 descriptor review adds only two optional strings:
 * RuntimeNetworkContextSnapshot.stable_underlay_sha256(9) and
 * EnhancementGrantRuleBinding.rule_provider_semantic_sha256(10). Removing
 * exactly those two field descriptors leaves the entire 3080 descriptor
 * unchanged, including every old field, enum, type and option. Missing proofs
 * stay empty; historical replay cannot prove a current underlay, provider
 * semantics, restored permission or eligibility to reuse passive health.
 * The 8c15 -> acec addition preserves every old descriptor and adds only
 * the optional receipt-only flag, response receipt and its two-field message.
 * Removing these plus the flag's synthetic oneof reproduces exact 8c15 bytes.
 * Captured OP117 omits the flag and keeps its complete legacy RuntimeConfig;
 * historical bodies are never treated as new receipt-only acknowledgements.
 * Historical settings previews still cannot be promoted. Raw resources,
 * provenance and body bytes stay immutable; only the reviewed outer transport
 * header is derived. This is not a current producer capture, dispatcher
 * negotiation test, authorization, or execution/effect evidence.
 */
// The acec -> 5adc change adds RuleDraftMetadata and only OP221's explicit
// all_profiles_metadata query plus metadata response. Exact descriptor stripping
// recovers all acec bytes; the 14 pinned families' allowed body closure excludes
// OP221 and decodes unchanged with both readers. The machine proof is
// scripts/tests/test_draft_metadata_descriptor_compatibility.py. No raw capture,
// provenance, scope or body changes; this still proves no current execution.
// The next hop from
// sha256:5adc43c712acef43c49f40aafd9265576b6b3fb1da39098a4113f4b8b1fb20fa
// adds RuntimeTargetAddressFilter and its four optional fields on the two
// evidence/cache read pairs. Stripping those additions restores the exact
// previous descriptor. The pinned bodies omit address and selected_address;
// their captured bytes remain historical, and replay proves no lookup result.
// The 66d6 -> ed03 hop adds only optional profile_introduction_sha256 field 6
// and its synthetic oneof to UiPreferences and UpdateUiPreferencesRequest.
// Removing those additions recovers the frozen 8239 descriptor byte for byte.
// All 225 pinned pairs retain their original bytes and decoded bodies. The
// allowed operations do not include UI preferences or establish guide state.
// The ed03 -> 75b9 review adds OP228 and its new descriptors plus
// ProfileSubscriptionMetadata.source_id (6). Stripping just those additions
// recovers the exact 8250 descriptor. The unchanged replay allowlist excludes
// OP228, and historical OP134 responses carry no subscription source identity.
// Replay never supplies that identity or establishes background-check consent.
// Wave V2-1 adds OP166, selector projections and UDP diagnostic fields.
// The descriptor compatibility suite recovers the exact previous descriptor
// and compares decoded bodies for every pinned pair. The allowlist excludes OP166.
internal object CapturedFixtureReplay {
    const val CAPTURE_FINGERPRINT = "sha256:ccf9eb9e94212d571dabc615f59f701bb143c59f073ffca820f4e6f87f2e5a46"
    // The V3-1 descriptor proof also preserves each original decoded body.
    // 3677 to d71f adds OP123 batch and display-only route evidence. Stripping
    // these fields, message and enum recovers the previous descriptor exactly.
    // c938 to f9c3 adds only the direct address-family explanation.
    // ca80 to 224c adds only RuntimeSelectionDetail.TCP_CONNECT_RACE (29).
    // 224c to cff2 adds only Android host VPN continuity diagnostics.
    // No captured request, response or operation closure is rewritten.
    private const val TARGET_FINGERPRINT = "sha256:cff21ae04dc8a11fcb8402e131eb69df189b895635ff34b6869da32096ac4e25"
    private const val MAX_BYTES = 4 * 1024 * 1024
    private data class Binding(val provenanceSHA256: String, val operations: Set<Int>)
    // These exact R16 resource families declare and hash the original capture bytes.
    // A later descriptor, changed resource/provenance, or another family needs a new review.
    private val bindings = mapOf(
        "ordinary_datagram_six_current" to Binding("5828398c849a710f15fa1a09e47e405e42afef87e457b717d78952e0d72fb266", setOf(142, 143)),
        "persistent_repair_core_current" to Binding("561bbab9c8fb104c4de347f708d3d75111fa0738ab4089786bb0b78011631c9f", setOf(120, 150, 151, 152, 153)),
        "persistent_repair_toggle_core_current" to Binding("5aebc208a95e6eacd470c881a930ff545341be64353588129e25cfe14e8321bc", setOf(120, 150, 151, 152, 153, 154)),
        "profile_repair_input_core_current" to Binding("1fd7b451756c74c5ec8ab9d3e763c57e08c416f2c4f2d20b811cfbe79cafc21c", setOf(120, 134, 135, 136, 137, 155, 156)),
        "runtime_transfer_core_current" to Binding("666b732ab09982f1dd5c1ff0ba0c5f809760a4d77da6c2c2001e2914840dd0b4", setOf(118)),
        "scoped_automatic_transfer_core_current" to Binding("0db10c6e60327908018a591891706acbfca67eac9c1d7ad8e477f26528284f52", setOf(162)),
        "scoped_persistent_core_current" to Binding("6aaab6a232590d4c84dc7d273c29ff6477b615a9eb2a6f967ef1e24f4c423b5d", setOf(150, 151, 152, 153)),
        "scoped_profile_repair_inputs_core_current" to Binding("bc99233ce3f79d82ce01f9f0b28619e0c157bb5dbe99fa0fb239ab5c1793938a", setOf(120, 134, 135, 136, 137, 155, 156)),
        "scoped_target_transfer_core_current" to Binding("b5232fa2003d6dbfd7c5157c60f53c197df9a2d7130a8457853ffb5de93d6fdc", setOf(162)),
        "scoped_temporary_native_core_current" to Binding("bc27b1bd55eca6bb3923320673108d437aa65837e6e94ce104d1f31e153f547b", setOf(146, 147, 148, 149, 158, 159)),
        "scoped_temporary_target_core_current" to Binding("520a0713ab419df4cab30400018a7e1a826db725669d41153890e174c1fe498b", setOf(120, 146, 147, 148, 149, 158, 159)),
        "scoped_transfer_direction_stop_current" to Binding("3aba1101762e895a42a972a4f1f4dd4f291ef7e88b3bd7df663d441a70574894", setOf(162)),
        "scoped_transfer_page_final_current" to Binding("e556ef85f2879e05d9ab8ac8d0add765e9b731e648d493dec4e48d7e79fe93a2", setOf(142, 162, 163)),
        "scoped_transfer_repeated_review_current" to Binding("cb5249ef168cff06db335e4d6396b2cbe15f9f84add6b872bd31b3414bd21a53", setOf(158, 159, 162)),
    )

    internal interface CapturedPair {
        val request: RequestEnvelope
        val response: ResponseEnvelope
        val requestBytes: ByteArray
        val responseBytes: ByteArray
        fun currentTransport(): TransportPair
    }

    internal class TransportPair internal constructor(
        val request: RequestEnvelope,
        val response: ResponseEnvelope,
    ) {
        /** Derived transport bytes, never described as the captured raw bytes. */
        val responseBytes: ByteArray get() = response.toByteArray()
    }

    private class ValidatedPair(
        override val request: RequestEnvelope,
        override val response: ResponseEnvelope,
        private val originalRequest: ByteArray,
        private val originalResponse: ByteArray,
    ) : CapturedPair {
        override val requestBytes: ByteArray get() = originalRequest.copyOf()
        override val responseBytes: ByteArray get() = originalResponse.copyOf()

        override fun currentTransport(): TransportPair {
            check(SchemaMetadata.SCHEMA_FINGERPRINT == TARGET_FINGERPRINT) { "historical replay descriptor review expired" }
            check(request.execute.operationCase != ExecuteRequest.OperationCase.PREVIEW_PROFILE_UPDATE) {
                "historical profile preview has no current settings summary; validate its old body only"
            }
            check(response.hasExecute()) { "captured error envelopes must remain raw negative controls" }
            val q = request.toBuilder().setSchemaFingerprint(TARGET_FINGERPRINT).build()
            val r = response.toBuilder().setSchemaFingerprint(TARGET_FINGERPRINT).build()
            // Changing only this outer transport field must retain every other
            // header, attachment, trace, mutation/CAS/time and unknown field.
            check(q.toBuilder().setSchemaFingerprint(CAPTURE_FINGERPRINT).build() == request)
            check(r.toBuilder().setSchemaFingerprint(CAPTURE_FINGERPRINT).build() == response)
            check(q.execute.toByteArray().contentEquals(request.execute.toByteArray()))
            check(r.execute.toByteArray().contentEquals(response.execute.toByteArray()))
            return TransportPair(q, r)
        }
    }

    /** A supplied directory can contain only exact copies of the pinned capture.
     * Fresh external producer output keeps its existing strict-current path;
     * it must not be relabelled through this historical adapter.
     */
    fun load(owner: Class<*>, family: String, stem: String, directory: String? = null): CapturedPair {
        check(SchemaMetadata.SCHEMA_FINGERPRINT == TARGET_FINGERPRINT) { "historical replay descriptor review expired" }
        val binding = requireNotNull(bindings[family]) { "unreviewed historical fixture family" }
        require(stem.isNotEmpty() && stem.length <= 256 && stem.split('/').all {
            it != "." && it != ".." && Regex("[A-Za-z0-9._-]+").matches(it)
        }) { "historical fixture member is invalid" }
        val provenanceBytes = requireNotNull(owner.getResourceAsStream("/$family/provenance.json")) {
            "pinned historical provenance is missing"
        }.use(::bounded)
        check(sha(provenanceBytes) == binding.provenanceSHA256) { "historical provenance changed" }
        val provenance = JSONObject(provenanceBytes.toString(Charsets.UTF_8))
        val declared = listOf("schema", "schema_fingerprint").filter(provenance::has).map(provenance::getString)
        check(declared.isNotEmpty() && declared.all { it == CAPTURE_FINGERPRINT }) { "historical provenance fingerprint differs" }
        val entries = provenance.getJSONArray("files")
        fun raw(side: String): ByteArray {
            val member = "$stem.$side.pb"
            val matches = (0 until entries.length()).map(entries::getJSONObject).filter { it.getString("name") == member }
            check(matches.size == 1) { "historical fixture member has no unique provenance pin" }
            val pin = matches.single()
            val input = if (directory.isNullOrBlank()) owner.getResourceAsStream("/$family/$member")
                else {
                    val base = File(directory).canonicalFile
                    val file = File(base, member).canonicalFile
                    require(file.path.startsWith(base.path + File.separator)) { "historical fixture directory escape" }
                    file.inputStream()
                }
            val bytes = requireNotNull(input) { "historical fixture member is missing" }.use(::bounded)
            check(bytes.size.toLong() == pin.getLong("bytes") && sha(bytes) == pin.getString("sha256")) {
                "historical fixture bytes differ from their capture provenance"
            }
            return bytes
        }
        val requestBytes = raw("request")
        val responseBytes = raw("response")
        val q = RequestEnvelope.parseFrom(requestBytes)
        val r = ResponseEnvelope.parseFrom(responseBytes)
        check(q.hasProtocolVersion() && r.hasProtocolVersion() && q.protocolVersion == 1 && q.protocolVersion == r.protocolVersion)
        check(q.hasSchemaFingerprint() && r.hasSchemaFingerprint() && q.schemaFingerprint == CAPTURE_FINGERPRINT && q.schemaFingerprint == r.schemaFingerprint) {
            "mixed or unknown captured envelope fingerprint"
        }
        check(q.hasRequestId() && q.requestId.isNotEmpty() && q.requestId == r.requestId && r.hasCompletedUnixMs() && r.completedUnixMs > 0)
        check(q.hasExecute() && q.execute.operationCase.number in binding.operations) { "unreviewed historical operation" }
        check(r.hasExecute() || r.hasError()) { "unexpected captured response kind" }
        if (r.hasExecute()) check(q.execute.operationCase.number == r.execute.resultCase.number) { "captured operation/result mismatch" }
        check(q.hasTraceContext() == r.hasTraceContext() && (!q.hasTraceContext() || q.traceContext == r.traceContext))
        return ValidatedPair(q, r, requestBytes, responseBytes)
    }

    private fun bounded(input: InputStream): ByteArray {
        val out = ByteArrayOutputStream()
        val buffer = ByteArray(8192)
        while (true) {
            val n = input.read(buffer)
            if (n < 0) break
            check(out.size() + n <= MAX_BYTES) { "historical fixture exceeds bounded capture size" }
            out.write(buffer, 0, n)
        }
        return out.toByteArray()
    }

    private fun sha(bytes: ByteArray): String = MessageDigest.getInstance("SHA-256").digest(bytes)
        .joinToString("") { (it.toInt() and 255).toString(16).padStart(2, '0') }
}
