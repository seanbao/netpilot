package app.netpilot.android

import android.content.Context
import android.system.Os
import android.util.Base64
import app.netpilot.contract.v1.*
import java.io.File
import java.io.FileOutputStream
import java.security.MessageDigest
import org.json.JSONArray
import org.json.JSONObject

/** Original one-pause UI evidence, independent from repair's six-record protocol. */
internal class PreservedDownloadPauseEvidence(context: Context, run: String,
    private val initial: TargetOperationIntentSnapshot, private val profile: String,
    private val target: RuntimeTargetIdentity, private val configuration: String, private val controlRevision: Long, private val coreLineage: String) {
    private val pendingFile = File(context.noBackupFilesDir, "netpilot-target-intent/intent.pb")
    private val draft = File(context.noBackupFilesDir, "netpilot-rule-drafts/documents.pb")
    private val initialDisk = disk()
    private val draftSHA = if (draft.exists()) sha(draft.readBytes()) else "absent"
    private val directory: File
    private val manifest: JSONObject
    private val capture: OwnedIntentDiskCapture
    private var typed: TargetOperationIntentSnapshot? = null
    private var closed = false
    init {
        check(Regex("[0-9a-f]{16}").matches(run) && !initial.hasIntent() && initial.revision.isNotBlank())
        val parent = File(context.noBackupFilesDir, "preserved-download-pause")
        check(parent.isDirectory || parent.mkdirs())
        directory = File(parent, run); check(!directory.exists() && directory.mkdir() && directory.canonicalFile.parentFile == parent.canonicalFile)
        Os.chmod(directory.path, 0x1c0)
        manifest = JSONObject().put("schema", "netpilot.preserved-download-pause.manifest.v1").put("run", run)
            .put("controlSchemaFingerprint", SchemaMetadata.SCHEMA_FINGERPRINT).put("profileId", profile)
            .put("target", original("target.pb", target.toByteArray(), "actual-original-target"))
            .put("configurationRevision", configuration).put("originalCoreLineage", coreLineage).put("controlRevisionUnsigned", java.lang.Long.toUnsignedString(controlRevision))
            .put("beforeSnapshot", original("before-snapshot.pb", initial.toByteArray(), "independent-intent-store-read"))
            .put("beforeDisk", initialDisk?.let { original("before-disk.pb", it, "original-disk-envelope").put("state", "present") } ?: JSONObject().put("state", "absent"))
            .put("originalRuleDraftSHA256OrAbsent", draftSHA).put("rawCaptureValidated", false).put("wholeRetentionPassed", false)
        check(pendingFile.parentFile!!.isDirectory)
        capture = OwnedIntentDiskCapture(pendingFile); capture.startWatching(); save()
    }
    fun observe(snapshot: TargetOperationIntentSnapshot): Boolean {
        check(!closed)
        if (!snapshot.hasIntent()) { check(typed == null && snapshot == initial || typed != null); return false }
        AndroidTargetOperationIntentValidation.snapshot(snapshot)
        check(snapshot.intent.hasTargetTransferControl()) { "foreign pending UI operation; do not acknowledge it" }
        val value = snapshot.intent.targetTransferControl.command
        check(value.profileId == profile && value.target == target && value.expectedConfigurationRevision == configuration &&
            value.expectedControlRevision == controlRevision && value.hasPaused() && value.paused)
        typed?.let { check(it == snapshot); return false }
        typed = snapshot
        manifest.put("typedPendingSnapshot", original("typed-pending-snapshot.pb", snapshot.toByteArray(), "independent-intent-store-read"))
            .put("typedOriginalIntent", original("typed-original-intent.pb", snapshot.intent.toByteArray(), "independent-intent-store-read"))
        save(); return true
    }
    fun isClosed(): Boolean = closed
    fun originalRef(): MutationRef = checkNotNull(typed) { "actual original UI pending was never observed" }.intent.targetTransferControl.mutationRef
    fun finish(after: TargetOperationIntentSnapshot?, query: QueryMutationResponse?): OwnedDownloadPauseIntentChain.Proof {
        check(!closed); closed = true
        val currentSeen = capture.containsCurrentBytes(); val rows = capture.finish(); val last = disk()
        val originals = JSONArray()
        rows.forEachIndexed { index, row -> originals.put(original("capture-$index.pb", row.second, "original-disk-envelope").put("ordinal", index)) }
        manifest.put("intentCaptureRecords", originals).put("rawCaptureFailureObserved", capture.failureObserved()).put("finalDiskObservedBeforeClose", currentSeen)
            .put("afterDisk", last?.let { original("after-disk.pb", it, "original-disk-envelope").put("state", "present") } ?: JSONObject().put("state", "absent"))
        after?.let { manifest.put("afterSnapshot", original("after-snapshot.pb", it.toByteArray(), "independent-intent-store-read")) }
        query?.let { manifest.put("originalQueryMutationResponse", original("query-mutation-response.pb", it.toByteArray(), "actual-typed-original-query-result")) }
        save() // Preserve all partial originals before any rejection, never synthesize a complete chain.
        check(!capture.failureObserved() && currentSeen && query != null && query.hasReceipt())
        check((if (draft.exists()) sha(draft.readBytes()) else "absent") == draftSHA)
        val proof = OwnedDownloadPauseIntentChain.validate(initial, initialDisk, checkNotNull(typed), checkNotNull(after), checkNotNull(last),
            rows.map { it.second }, profile, target, configuration, controlRevision, coreLineage, query)
        manifest.put("rawCaptureValidated", true).put("captureCount", 2).put("typedOriginalCount", 1)
            .put("finalIntentDiskSHA256", proof.finalDiskSHA256); save(); return proof
    }
    fun reference() = JSONObject().put("relativeManifest", "preserved-download-pause/${directory.name}/manifest.json")
        .put("manifestSHA256", sha(File(directory, "manifest.json").readBytes())).put("rawCaptureValidated", manifest.getBoolean("rawCaptureValidated"))
        .put("wholeRetentionPassed", false)
    private fun disk(): ByteArray? = if (!pendingFile.exists()) null else pendingFile.readBytes().also { check(it.size in 40..40 * 1024) }
    private fun original(name: String, raw: ByteArray, origin: String): JSONObject {
        check(raw.size <= 40 * 1024)
        val file = File(directory, name); check(!file.exists() && file.createNewFile()); Os.chmod(file.path, 0x180)
        FileOutputStream(file).use { it.write(raw); it.fd.sync() }
        return JSONObject().put("name", name).put("sha256", sha(raw)).put("bytes", raw.size).put("origin", origin)
    }
    private fun save() {
        val file = File(directory, "manifest.json.next"); check(!file.exists() && file.createNewFile()); Os.chmod(file.path, 0x180)
        FileOutputStream(file).use { it.write(manifest.toString(2).toByteArray()); it.fd.sync() }
        check(file.renameTo(File(directory, "manifest.json")))
    }
    companion object {
        /** Recovery only rechecks retained originals; it never creates an observer, new intent or new authority. */
        fun restoreValidated(context: Context, report: JSONObject, initial: TargetOperationIntentSnapshot, profile: String,
            lineage: String): OwnedDownloadPauseIntentChain.Proof {
            val run = report.getString("run_id"); check(Regex("[0-9a-f]{16}").matches(run))
            val ref = report.getJSONObject("owned_pause_intent_evidence")
            check(ref.getString("relativeManifest") == "preserved-download-pause/$run/manifest.json")
            val directory = File(context.noBackupFilesDir, "preserved-download-pause/$run").canonicalFile
            check(directory.parentFile?.parentFile == context.noBackupFilesDir.canonicalFile)
            val raw = File(directory, "manifest.json").readBytes(); check(hash(raw) == ref.getString("manifestSHA256"))
            val m = JSONObject(raw.toString(Charsets.UTF_8))
            check(m.getString("schema") == "netpilot.preserved-download-pause.manifest.v1" && m.getString("run") == run &&
                m.getString("profileId") == profile && m.getString("controlSchemaFingerprint") == SchemaMetadata.SCHEMA_FINGERPRINT &&
                m.getString("originalCoreLineage") == lineage && m.getBoolean("rawCaptureValidated") && !m.getBoolean("rawCaptureFailureObserved") &&
                m.getBoolean("finalDiskObservedBeforeClose") && m.getInt("captureCount") == 2 && m.getInt("typedOriginalCount") == 1)
            fun original(value: JSONObject): ByteArray {
                val name = value.getString("name"); check(Regex("[A-Za-z0-9_.-]+").matches(name))
                val file = File(directory, name); check(file.isFile && !java.nio.file.Files.isSymbolicLink(file.toPath()) && file.length() in 0..40L * 1024)
                return file.readBytes().also { check(it.size == value.getInt("bytes") && hash(it) == value.getString("sha256")) }
            }
            check(TargetOperationIntentSnapshot.parseFrom(original(m.getJSONObject("beforeSnapshot"))) == initial)
            val oldDisk = m.getJSONObject("beforeDisk").let { if (it.getString("state") == "absent") null else original(it) }
            check((oldDisk?.let(::hash) ?: "absent") == report.getJSONObject("original_documents").getString("netpilot-target-intent/intent.pb"))
            check(m.getString("originalRuleDraftSHA256OrAbsent") == report.getJSONObject("original_documents").getString("netpilot-rule-drafts/documents.pb"))
            val target = RuntimeTargetIdentity.parseFrom(original(m.getJSONObject("target")))
            check(target == RuntimeTargetIdentity.parseFrom(Base64.decode(report.getString("ui_expected_target_base64"), Base64.NO_WRAP)))
            val configuration = report.getString("ui_expected_configuration_revision")
            val control = java.lang.Long.parseUnsignedLong(report.getString("ui_expected_control_revision_unsigned"))
            check(m.getString("configurationRevision") == configuration && m.getString("controlRevisionUnsigned") == java.lang.Long.toUnsignedString(control))
            val rows = m.getJSONArray("intentCaptureRecords"); check(rows.length() == 2)
            val captures = (0 until rows.length()).map { index -> rows.getJSONObject(index).also { check(it.getInt("ordinal") == index) }.let(::original) }
            return OwnedDownloadPauseIntentChain.validate(initial, oldDisk,
                TargetOperationIntentSnapshot.parseFrom(original(m.getJSONObject("typedPendingSnapshot"))),
                TargetOperationIntentSnapshot.parseFrom(original(m.getJSONObject("afterSnapshot"))), original(m.getJSONObject("afterDisk")), captures,
                profile, target, configuration, control, lineage, QueryMutationResponse.parseFrom(original(m.getJSONObject("originalQueryMutationResponse"))))
        }
        private fun hash(raw: ByteArray) = MessageDigest.getInstance("SHA-256").digest(raw).joinToString("") { "%02x".format(it.toInt() and 255) }
    }
    private fun sha(raw: ByteArray) = MessageDigest.getInstance("SHA-256").digest(raw).joinToString("") { "%02x".format(it.toInt() and 255) }
}
