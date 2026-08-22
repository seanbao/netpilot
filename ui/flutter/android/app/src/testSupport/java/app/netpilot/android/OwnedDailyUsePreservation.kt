package app.netpilot.android

import app.netpilot.contract.v1.*
import java.io.File
import java.io.ByteArrayOutputStream

/** Test-only custody; unknown Core work is never repaired by another initializer or mutation. */
internal class OwnedDailyUseCoreFence(initialVersion: StateVersion) {
    private enum class Owner { OpenKnown, CloseUnknown, ClosedKnown, ReopenUnknown }
    private var owner = Owner.OpenKnown
    private var pending: MutationRef? = null
    private var latest = initialVersion

    init { check(initialVersion.lineage.isNotBlank() && initialVersion.generation != 0L) }

    val ownerState: String get() = owner.name
    val unresolvedMutation: MutationRef? get() = pending
    fun requireOpen() {
        check(owner == Owner.OpenKnown && pending == null) { "Core outcome is unknown; retain the fixture without reinitializing or deleting it" }
    }
    fun beginMutation(ref: MutationRef) { requireOpen(); pending = ref }
    fun requireAcknowledgedSnapshot(observed: StateVersion) {
        requireOpen()
        check(observed == latest) { "catalogue is not the original acknowledged Core snapshot; do not adopt later fixture metadata" }
    }
    fun committed(receipt: MutationReceipt) {
        check(receipt.hasRef() && receipt.ref == pending && receipt.state == MutationState.MUTATION_STATE_COMMITTED &&
            receipt.terminalUnixMs > 0 && receipt.hasStateVersion()) { "original Core mutation terminal is not proven" }
        covers(receipt.stateVersion)
        pending = null
    }
    fun beginClose() { requireOpen(); owner = Owner.CloseUnknown }
    fun closed() { check(owner == Owner.CloseUnknown); owner = Owner.ClosedKnown }
    fun beginReopen() { check(owner == Owner.ClosedKnown && pending == null); owner = Owner.ReopenUnknown }
    fun reopened(observed: StateVersion) { check(owner == Owner.ReopenUnknown); covers(observed); owner = Owner.OpenKnown }
    private fun covers(observed: StateVersion) {
        check(observed.lineage == latest.lineage && java.lang.Long.compareUnsigned(observed.generation, latest.generation) >= 0) {
            "Core lineage changed or its acknowledged version regressed"
        }
        latest = observed
    }
}

/** Full acknowledged summaries, including timestamps. Active may only follow fixture selection. */
internal class OwnedDailyUseProfiles(private val originalActive: String, initial: List<ProfileSummary>) {
    private val originals = inventory(originalActive, initial)
    private val owned = linkedMapOf<String, ProfileSummary>()

    init {
        check(originalActive.isNotBlank() && originals.isNotEmpty() && originalActive in originals)
        check(initial.sortedWith(compareByDescending<ProfileSummary> { it.updatedUnixSeconds }.thenBy { it.id }).first().id == originalActive) {
            "original active is not Core's natural Delete fallback; do not mutate or Activate it"
        }
    }
    fun register(id: String, expectedContent: String, active: String, current: List<ProfileSummary>) {
        check(id.isNotBlank() && id !in originals && id !in owned)
        val rows = inventory(active, current)
        check(rows.keys == originals.keys + owned.keys + id)
        verifyKnown(active, rows, except = id)
        val summary = checkNotNull(rows[id])
        check(summary.contentSha256 == expectedContent && summary.sourceName.isNotBlank()) { "created fixture content/source is unproven" }
        owned[id] = summary
    }
    fun changed(id: String, expectedContent: String, active: String, current: List<ProfileSummary>) {
        val expected = checkNotNull(owned[id])
        val rows = inventory(active, current)
        check(rows.keys == originals.keys + owned.keys)
        verifyKnown(active, rows, except = id)
        val summary = checkNotNull(rows[id])
        check(summary.contentSha256 == expectedContent && summary.sourceName == expected.sourceName) { "acknowledged fixture source changed" }
        owned[id] = summary
    }
    fun beforeDelete(id: String, active: String, current: List<ProfileSummary>): ProfileSummary {
        val rows = inventory(active, current)
        check(rows.keys == originals.keys + owned.keys)
        verifyKnown(active, rows)
        return checkNotNull(owned[id]).let { checkNotNull(current.singleOrNull { row -> row.id == id }) }
    }
    fun deleted(id: String, active: String, current: List<ProfileSummary>) {
        check(owned.remove(id) != null)
        val rows = inventory(active, current)
        check(rows.keys == originals.keys + owned.keys)
        verifyKnown(active, rows)
    }
    fun complete(active: String, current: List<ProfileSummary>) {
        check(owned.isEmpty() && active == originalActive && inventory(active, current) == originals) {
            "original full profile metadata or natural active selection changed"
        }
    }
    private fun verifyKnown(active: String, rows: Map<String, ProfileSummary>, except: String? = null) {
        check(active == originalActive || active in owned || active == except) { "foreign active selection changed" }
        for ((id, expected) in originals + owned) if (id != except) {
            check(rows[id] == expected) { "original or acknowledged fixture full metadata changed; no deletion is authorized" }
        }
    }
    private fun inventory(active: String, rows: List<ProfileSummary>): Map<String, ProfileSummary> {
        check(rows.all { it.id.isNotBlank() && it.active == (it.id == active) } && rows.map { it.id }.distinct().size == rows.size)
        return rows.associate { it.id to it.toBuilder().clearActive().build() }
    }
}

/** No global clock: preserve actual bytes and freeze this run's exact draft write intents. */
internal class OwnedDailyUseDrafts(private val file: File) {
    private val initialBytes = readPresentCanonical()
    private val originals = ReadRuleDraftResponse.parseFrom(initialBytes).documentsList
    private val allowed = linkedMapOf<Pair<String, String>, MutableSet<RuleDraftDocument>>()

    init { check(originals.size < AndroidRuleDraftStore.MAX_DOCUMENTS) { "no capacity for the complete draft scenario" } }
    fun intend(document: RuleDraftDocument) {
        check(originals.none { it.profileId == document.profileId }) { "new fixture profile already owns private input" }
        allowed.getOrPut(document.profileId to document.ruleId) { linkedSetOf() }.add(document)
    }
    fun owned(profile: String, observed: List<RuleDraftDocument>): List<RuleDraftDocument> {
        unchangedOriginals()
        check(observed.all { it.profileId == profile && it in allowed[it.profileId to it.ruleId].orEmpty() }) {
            "foreign draft key/content/write identity appeared; retain its profile and input"
        }
        return observed
    }
    fun unchangedOriginals() {
        val current = ReadRuleDraftResponse.parseFrom(readPresentCanonical()).documentsList
        check(current.filter { it !in allowed[it.profileId to it.ruleId].orEmpty() } == originals) {
            "global private input changed beyond this run's exact draft intents"
        }
    }
    fun complete() { check(readPresentCanonical().contentEquals(initialBytes)) { "original private document bytes changed; never restore them by writing an old snapshot" } }
    private fun boundedBytes(): ByteArray = file.inputStream().use { input ->
        val output = ByteArrayOutputStream()
        val buffer = ByteArray(8192)
        while (true) {
            val count = input.read(buffer)
            if (count < 0) break
            check(output.size() + count <= AndroidRuleDraftStore.MAX_SNAPSHOT_BYTES) { "global draft snapshot grew beyond its bound" }
            output.write(buffer, 0, count)
        }
        output.toByteArray()
    }
    private fun readPresentCanonical(): ByteArray {
        check(file.isFile && file.length() in 0..AndroidRuleDraftStore.MAX_SNAPSHOT_BYTES.toLong()) {
            "fresh global RuleDraft file must already exist and be bounded; absent input is not pre-created or waived"
        }
        val bytes = boundedBytes()
        // Production validation covers every document, duplicate key, JSON and per-profile limit.
        AndroidRuleDraftStore(file).read(ReadRuleDraftRequest.newBuilder().setProfileId("daily-use-preservation-validation").build())
        val response = ReadRuleDraftResponse.parseFrom(bytes)
        val canonical = ReadRuleDraftResponse.newBuilder().addAllDocuments(response.documentsList.sortedWith(
            compareBy<RuleDraftDocument> { it.profileId }.thenBy { it.ruleId })).build().toByteArray()
        check(bytes.contentEquals(canonical) && file.isFile && boundedBytes().contentEquals(bytes)) {
            "global draft bytes are unstable or noncanonical; do not mutate them"
        }
        return bytes
    }
}
