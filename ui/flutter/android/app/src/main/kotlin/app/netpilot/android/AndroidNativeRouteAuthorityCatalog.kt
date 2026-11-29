package app.netpilot.android

import io.nekohasekai.mihomo.Mihomo
import java.nio.charset.CodingErrorAction
import java.security.MessageDigest
import java.util.Collections

internal interface AndroidNativeRouteAuthorityCatalogPort {
    /** Captures/publishes native inspection state on the control lane; never a flow callback. */
    fun begin(): String
    fun page(captureID: String, offset: Int): String
    fun validate(captureID: String): String
}

/** Real generated JNI bindings; no reflection, fixture fallback or UI-supplied catalog. */
internal object AndroidMihomoRouteAuthorityCatalogNative : AndroidNativeRouteAuthorityCatalogPort {
    override fun begin(): String = Mihomo.beginRouteAuthorityCatalogReadJSON()
    override fun page(captureID: String, offset: Int): String =
        Mihomo.readRouteAuthorityCatalogPageJSON(captureID, offset)
    override fun validate(captureID: String): String = Mihomo.validateRouteAuthorityCatalogReadJSON(captureID)
}

internal data class AndroidNativeRouteAuthoritySource(
    val nativeEpoch: Long,
    val ruleRevision: String,
    val proxyRevision: String,
)

internal data class AndroidNativeRouteAuthorityPageDescriptor(
    val offset: Int,
    val count: Int,
    val sizeBytes: Int,
    val sha256: String,
)

internal data class AndroidNativeRouteAuthorityHeader(
    val captureID: String,
    val source: AndroidNativeRouteAuthoritySource,
    val loadedArtifactSHA256: String,
    val nativeRuntimeToken: String,
    val ruleObjectCount: Int,
    val bindingCount: Int,
    val totalPageBytes: Int,
    val pages: List<AndroidNativeRouteAuthorityPageDescriptor>,
)

internal data class AndroidNativeRouteAuthorityDependency(
    val kind: String,
    val name: String,
    val available: Boolean,
    val revision: String,
)

internal data class AndroidNativeRouteAuthorityRule(
    val ruleSpace: String,
    val ruleIndex: Int,
    val ruleFingerprint: String,
    val bindingOrdinal: Int,
    val ruleKind: String,
    val ruleValue: String,
    val ruleDescriptorKnown: Boolean,
    val ruleProviderSemanticSHA256: String?,
    val resolutionKind: String,
    val originalAdapter: String,
    val adapterKind: String,
    val adapterIsGroup: Boolean,
    val disposition: String,
    val disabled: Boolean,
    val dependencies: List<AndroidNativeRouteAuthorityDependency>,
)

internal object AndroidNativeRouteAuthorityCodec {
    private const val SCHEMA_VERSION = 2
    const val MAX_PAGE_BYTES = 64 * 1024
    const val MAX_TOTAL_BYTES = 8 * 1024 * 1024
    const val MAX_BINDINGS = 32_768
    const val MAX_RULE_OBJECTS = 8_192
    private val SHA = Regex("sha256:[0-9a-f]{64}")
    private val TOKEN = Regex("[0-9a-f]{32}")
    private val GROUPS = setOf("Relay", "Selector", "Fallback", "URLTest", "LoadBalance")

    fun header(raw: String): AndroidNativeRouteAuthorityHeader {
        val size = utf8(raw).size
        require(size <= MAX_PAGE_BYTES) { "native catalog header exceeds byte bound" }
        val value = BoundedNativeJSON(raw).objectValue()
        value.keysExactly(setOf("schema_version", "capture_id", "source", "loaded_artifact_sha256", "native_runtime_token", "mode", "rule_object_count", "binding_count", "complete", "omitted_rule_count", "total_page_bytes", "pages"))
        require(value.uint32("schema_version") == SCHEMA_VERSION && value.string("mode") == "rule")
        require(value.boolean("complete") && value.uint32("omitted_rule_count") == 0) { "native catalog is incomplete" }
        val capture = value.string("capture_id").also { require(TOKEN.matches(it)) }
        val runtime = value.string("native_runtime_token").also { require(TOKEN.matches(it)) }
        val source = value.getValue("source").nativeObject()
        source.keysExactly(setOf("native_epoch", "rule_revision", "proxy_revision"))
        val nativeEpoch = source.uint64("native_epoch").also { require(it != 0L) }
        val rules = sha(source.string("rule_revision"))
        val proxies = sha(source.string("proxy_revision"))
        val objects = value.uint32("rule_object_count").also { require(it in 0..MAX_RULE_OBJECTS) }
        val bindings = value.uint32("binding_count").also { require(it in 0..MAX_BINDINGS) }
        val totalBytes = value.uint32("total_page_bytes").also { require(it in 0..MAX_TOTAL_BYTES - size) }
        var next = 0
        var sumBytes = 0
        val pages = value.array("pages", 512).map { rawPage ->
            val page = rawPage.nativeObject()
            page.keysExactly(setOf("offset", "count", "size_bytes", "sha256"))
            val offset = page.uint32("offset").also { require(it == next) { "native catalog pages overlap or skip rows" } }
            val count = page.uint32("count").also { require(it in 1..128) }
            val pageSize = page.uint32("size_bytes").also { require(it in 1..MAX_PAGE_BYTES) }
            next += count
            sumBytes += pageSize
            require(next <= bindings && sumBytes <= totalBytes)
            AndroidNativeRouteAuthorityPageDescriptor(offset, count, pageSize, sha(page.string("sha256")))
        }
        require(next == bindings && sumBytes == totalBytes)
        require(bindings == 0 || objects > 0)
        return AndroidNativeRouteAuthorityHeader(capture, AndroidNativeRouteAuthoritySource(nativeEpoch, rules, proxies),
            sha(value.string("loaded_artifact_sha256")), runtime, objects, bindings, totalBytes, frozenCatalogList(pages))
    }

    fun page(raw: String, header: AndroidNativeRouteAuthorityHeader, descriptor: AndroidNativeRouteAuthorityPageDescriptor): List<AndroidNativeRouteAuthorityRule> {
        val bytes = utf8(raw)
        require(bytes.size == descriptor.sizeBytes && bytes.size <= MAX_PAGE_BYTES)
        require(digest(bytes) == descriptor.sha256) { "native catalog page bytes differ from captured manifest" }
        val value = BoundedNativeJSON(raw, maxStringLength = MAX_PAGE_BYTES).objectValue()
        value.keysExactly(setOf("schema_version", "capture_id", "offset", "rows"))
        require(value.uint32("schema_version") == SCHEMA_VERSION && value.string("capture_id") == header.captureID && value.uint32("offset") == descriptor.offset)
        val rows = value.array("rows", 128).mapIndexed { index, row -> rule(row.nativeObject(), descriptor.offset + index) }
        require(rows.size == descriptor.count)
        return frozenCatalogList(rows)
    }

    private fun rule(value: Map<String, Any?>, ordinal: Int): AndroidNativeRouteAuthorityRule {
        value.keysExactly(setOf("binding_ordinal", "rule_space", "rule_index", "rule_fingerprint", "rule_kind",
            "rule_value", "rule_descriptor_known", "rule_provider_semantic_sha256", "resolution_kind", "original_adapter",
            "adapter_kind", "adapter_is_group", "disposition", "disabled", "dependencies"), setOf("rule_provider_semantic_sha256"))
        require(value.uint32("binding_ordinal") == ordinal)
        val ruleKind = text(value.string("rule_kind"))
        val ruleValue = value.string("rule_value").also { require(utf8(it).size <= MAX_PAGE_BYTES && it.none(Char::isISOControl)) }
        val providerHash = if ("rule_provider_semantic_sha256" in value) sha(value.string("rule_provider_semantic_sha256")) else null
        val space = text(value.string("rule_space"))
        require(space == "main" || space.startsWith("sub:") && space.length > 4)
        val index = value.uint32("rule_index").also { require(it in 0 until MAX_RULE_OBJECTS) }
        val fingerprint = sha(value.string("rule_fingerprint"))
        val kind = value.string("resolution_kind").also { require(it in setOf("concrete_rule", "profile_fallback")) }
        val adapter = text(value.string("original_adapter"))
        val adapterKind = text(value.string("adapter_kind"), allowEmpty = true)
        val isGroup = value.boolean("adapter_is_group")
        require(isGroup == (adapterKind in GROUPS))
        val disposition = value.string("disposition").also { require(it in setOf("route", "reject", "managed", "unavailable", "unknown")) }
        if (adapterKind in setOf("Reject", "RejectDrop")) require(disposition == "reject")
        if (adapterKind in setOf("Pass", "PassRule", "Rematch", "Dns")) require(disposition == "managed")
        val dependencies = value.array("dependencies", 64).map { rawDependency ->
            val dep = rawDependency.nativeObject()
            dep.keysExactly(setOf("kind", "name", "revision", "available"))
            val dependencyKind = dep.string("kind").also { require(it in setOf("rule_provider", "proxy_provider", "proxy_group")) }
            val available = dep.boolean("available")
            val revision = dep.string("revision")
            if (available) sha(revision) else require(revision.isEmpty())
            AndroidNativeRouteAuthorityDependency(dependencyKind, text(dep.string("name")), available, revision)
        }
        require(dependencies.map { it.kind to it.name }.toSet().size == dependencies.size)
        return AndroidNativeRouteAuthorityRule(space, index, fingerprint, ordinal, ruleKind, ruleValue, value.boolean("rule_descriptor_known"),
            providerHash, kind, adapter, adapterKind, isGroup,
            disposition, value.boolean("disabled"), frozenCatalogList(dependencies))
    }

    fun sha(value: String): String = value.also { require(SHA.matches(it)) }

    fun utf8(value: String): ByteArray {
        val encoder = Charsets.UTF_8.newEncoder().onMalformedInput(CodingErrorAction.REPORT).onUnmappableCharacter(CodingErrorAction.REPORT)
        val buffer = encoder.encode(java.nio.CharBuffer.wrap(value))
        return ByteArray(buffer.remaining()).also(buffer::get)
    }

    private fun text(value: String, allowEmpty: Boolean = false): String = value.also {
        require((allowEmpty || it.isNotEmpty()) && it == it.trim() && utf8(it).size <= 512 && it.none(Char::isISOControl))
    }

    private fun digest(bytes: ByteArray): String = "sha256:" + MessageDigest.getInstance("SHA-256").digest(bytes).joinToString("") { "%02x".format(it) }
}

internal fun <T> frozenCatalogList(items: Collection<T>): List<T> = Collections.unmodifiableList(ArrayList(items))
