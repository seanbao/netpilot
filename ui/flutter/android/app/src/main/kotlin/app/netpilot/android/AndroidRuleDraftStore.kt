package app.netpilot.android

import app.netpilot.contract.v1.DeleteRuleDraftRequest
import app.netpilot.contract.v1.DeleteRuleDraftResponse
import app.netpilot.contract.v1.ReadRuleDraftRequest
import app.netpilot.contract.v1.ReadRuleDraftResponse
import app.netpilot.contract.v1.RuleDraftDocument
import app.netpilot.contract.v1.WriteRuleDraftRequest
import app.netpilot.contract.v1.WriteRuleDraftResponse
import java.io.File
import java.io.FileOutputStream
import java.security.MessageDigest
import app.netpilot.contract.v1.RuleDraftMetadata
import java.nio.ByteBuffer
import java.nio.charset.CodingErrorAction
import java.nio.charset.StandardCharsets
import org.json.JSONObject
import org.json.JSONTokener

/** Private UI documents. This store never changes Core rules or VPN state. */
internal class AndroidRuleDraftStore(
    private val file: File,
    private val nowMs: () -> Long = System::currentTimeMillis,
    private val replace: (File, ByteArray) -> Unit = ::replacePrivateWorkingSnapshot,
) {
    @Synchronized
    fun read(request: ReadRuleDraftRequest): ReadRuleDraftResponse {
        if (request.hasAllProfilesMetadata()) {
            require(request.allProfilesMetadata && request.profileId.isEmpty() && !request.hasRuleId()) {
                "global draft catalog requires the explicit metadata query"
            }
            // Use this process singleton's existing lock and snapshot. Do not
            // construct a second store or return up to 12 MiB of JSON bodies.
            val metadata = load().sortedWith(compareByDescending<RuleDraftDocument> { it.updatedUnixMs }
                .thenBy { it.profileId }.thenBy { it.ruleId }).map { document ->
                val bytes = document.json.toByteArray()
                try {
                    RuleDraftMetadata.newBuilder().setProfileId(document.profileId)
                        .setRuleId(document.ruleId).setWriteId(document.writeId)
                        .setUpdatedUnixMs(document.updatedUnixMs).setContentSizeBytes(bytes.size)
                        .setContentSha256("sha256:" + MessageDigest.getInstance("SHA-256").digest(bytes)
                            .joinToString("") { "%02x".format(it) }).build()
                } finally { bytes.fill(0) }
            }
            return ReadRuleDraftResponse.newBuilder().addAllMetadata(metadata).build().also {
                // Worst-case identities remain below the existing 2 MiB limit.
                check(it.serializedSize <= 1024 * 1024) { "draft catalog exceeds its byte limit" }
            }
        }
        validateKey(request.profileId, if (request.hasRuleId()) request.ruleId else "")
        val documents = load().filter { document ->
            document.profileId == request.profileId &&
                (!request.hasRuleId() || document.ruleId == request.ruleId)
        }.sortedWith(compareByDescending<RuleDraftDocument> { it.updatedUnixMs }.thenBy { it.ruleId })
        return ReadRuleDraftResponse.newBuilder().addAllDocuments(documents).build()
    }

    @Synchronized
    fun write(request: WriteRuleDraftRequest): WriteRuleDraftResponse {
        require(request.hasDocument()) { "rule draft document is required" }
        val input = request.document
        validateDocument(input, requireTimestamp = true)
        val clock = nowMs()
        require(clock > 0 && input.updatedUnixMs <= clock + 5 * 60 * 1000L) {
            "rule draft timestamp is outside the accepted clock range"
        }
        val documents = load().toMutableList()
        val index = documents.indexOfFirst { it.profileId == input.profileId && it.ruleId == input.ruleId }
        val existing = documents.getOrNull(index)
        if (existing?.writeId == input.writeId) {
            check(existing.json == input.json) { "rule draft write identity belongs to different content" }
            return WriteRuleDraftResponse.newBuilder().setDocument(existing).build()
        }
        check((existing?.writeId ?: "") == request.expectedWriteId) {
            "rule draft changed; reload before saving"
        }
        if (existing == null) {
            check(documents.size < MAX_DOCUMENTS && documents.count { it.profileId == input.profileId } < MAX_PROFILE_DOCUMENTS) {
                "rule draft capacity reached"
            }
        }
        // The document and its opaque JSON share the UI's timestamp. Host
        // validates bounds, but must not silently rewrite either projection.
        val document = input
        if (index < 0) documents.add(document) else documents[index] = document
        save(documents)
        return WriteRuleDraftResponse.newBuilder().setDocument(document).build()
    }

    @Synchronized
    fun delete(request: DeleteRuleDraftRequest): DeleteRuleDraftResponse {
        require(request.hasKey()) { "rule draft key is required" }
        validateKey(request.key.profileId, request.key.ruleId)
        require(validIdentity(request.expectedWriteId)) { "rule draft delete requires the exact write identity" }
        val documents = load()
        val existing = documents.firstOrNull { it.profileId == request.key.profileId && it.ruleId == request.key.ruleId }
        if (existing == null) return DeleteRuleDraftResponse.getDefaultInstance()
        check(existing.writeId == request.expectedWriteId) { "rule draft changed; newer input was kept" }
        save(documents.filterNot { it === existing })
        return DeleteRuleDraftResponse.getDefaultInstance()
    }

    private fun load(): List<RuleDraftDocument> {
        if (!file.exists()) return emptyList()
        check(file.isFile && file.length() in 0..MAX_SNAPSHOT_BYTES.toLong()) { "rule draft storage is invalid" }
        val bytes = file.inputStream().use { input ->
            val output = java.io.ByteArrayOutputStream()
            val buffer = ByteArray(8192)
            while (true) {
                val count = input.read(buffer)
                if (count < 0) break
                check(output.size() + count <= MAX_SNAPSHOT_BYTES) { "rule draft storage exceeds its byte limit" }
                output.write(buffer, 0, count)
            }
            output.toByteArray()
        }
        try {
            val snapshot = ReadRuleDraftResponse.parseFrom(bytes)
            check(snapshot.metadataCount == 0) { "draft storage contains catalog metadata" }
            val documents = snapshot.documentsList
            check(documents.size <= MAX_DOCUMENTS) { "rule draft storage exceeds its document limit" }
            val keys = HashSet<Pair<String, String>>()
            val counts = HashMap<String, Int>()
            documents.forEach { document ->
                validateDocument(document, requireTimestamp = true)
                check(keys.add(document.profileId to document.ruleId)) { "rule draft storage contains duplicate identities" }
                counts[document.profileId] = (counts[document.profileId] ?: 0) + 1
                check(counts.getValue(document.profileId) <= MAX_PROFILE_DOCUMENTS) { "rule draft storage exceeds profile capacity" }
            }
            return documents
        } catch (_: Exception) {
            throw IllegalStateException("rule draft storage could not be read; existing input was kept")
        } finally {
            bytes.fill(0)
        }
    }

    private fun save(documents: List<RuleDraftDocument>) {
        val encoded = ReadRuleDraftResponse.newBuilder().addAllDocuments(
            documents.sortedWith(compareBy<RuleDraftDocument> { it.profileId }.thenBy { it.ruleId }),
        ).build().toByteArray()
        try {
            check(encoded.size <= MAX_SNAPSHOT_BYTES) { "rule draft storage exceeds its byte limit" }
            // An empty protobuf is represented by an empty list on read.
            replace(file, encoded)
        } catch (_: Exception) {
            throw IllegalStateException("rule draft could not be saved; previous input was kept")
        } finally {
            encoded.fill(0)
        }
    }

    private fun validateDocument(document: RuleDraftDocument, requireTimestamp: Boolean) {
        validateKey(document.profileId, document.ruleId)
        require(validIdentity(document.writeId)) { "rule draft write identity is invalid" }
        require(!requireTimestamp || document.updatedUnixMs > 0) { "rule draft timestamp is invalid" }
        require(document.json.size() in 1..MAX_DOCUMENT_BYTES) { "rule draft JSON exceeds its byte limit" }
        val bytes = document.json.toByteArray()
        try {
            val text = StandardCharsets.UTF_8.newDecoder()
                .onMalformedInput(CodingErrorAction.REPORT).onUnmappableCharacter(CodingErrorAction.REPORT)
                .decode(ByteBuffer.wrap(bytes)).toString()
            var depth = 0
            var quoted = false
            var escaped = false
            text.forEach { character ->
                if (quoted) {
                    if (escaped) escaped = false else if (character == '\\') escaped = true else if (character == '"') quoted = false
                } else when (character) {
                    '"' -> quoted = true
                    '{', '[' -> { depth++; require(depth <= 32) }
                    '}', ']' -> depth--
                }
            }
            val tokener = JSONTokener(text)
            require(tokener.nextValue() is JSONObject && tokener.nextClean() == 0.toChar())
        } catch (_: Exception) {
            throw IllegalArgumentException("rule draft must contain one bounded UTF-8 JSON object")
        } finally {
            bytes.fill(0)
        }
    }

    companion object {
        const val MAX_DOCUMENT_BYTES = 48 * 1024
        const val MAX_PROFILE_DOCUMENTS = 16
        const val MAX_DOCUMENTS = 256
        const val MAX_SNAPSHOT_BYTES = MAX_DOCUMENTS * (MAX_DOCUMENT_BYTES + 1024)

        private fun validIdentity(value: String) = value.isNotEmpty() && value.length <= 256 &&
            value == value.trim() && value.none(Char::isISOControl)

        private fun validateKey(profileId: String, ruleId: String) {
            require(validIdentity(profileId) && (ruleId.isEmpty() || validIdentity(ruleId))) { "rule draft key is invalid" }
        }
    }
}

internal fun replacePrivateWorkingSnapshot(file: File, bytes: ByteArray) {
    val parent = requireNotNull(file.parentFile)
    check(parent.isDirectory || parent.mkdirs()) { "private working directory is unavailable" }
    check(parent.setReadable(false, false) && parent.setWritable(false, false) && parent.setExecutable(false, false))
    check(parent.setReadable(true, true) && parent.setWritable(true, true) && parent.setExecutable(true, true))
    val temporary = File.createTempFile(".working-snapshot-", ".tmp", parent)
    try {
        check(temporary.setReadable(false, false) && temporary.setWritable(false, false))
        check(temporary.setReadable(true, true) && temporary.setWritable(true, true))
        FileOutputStream(temporary).use { output -> output.write(bytes); output.fd.sync() }
        check(temporary.renameTo(file)) { "private working snapshot could not be installed" }
    } finally {
        temporary.delete()
    }
}
