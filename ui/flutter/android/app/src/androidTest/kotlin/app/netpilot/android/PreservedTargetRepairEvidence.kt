package app.netpilot.android

import android.content.Context
import android.system.Os
import app.netpilot.contract.v1.*
import java.io.File
import java.io.FileOutputStream
import java.security.MessageDigest
import org.json.JSONArray
import org.json.JSONObject

/** Private originals only. This collector never sends, queries, ACKs or edits a product operation. */
internal class PreservedTargetRepairEvidence(
    context: Context,
    run: String,
    targetLabRun: String,
    private val mode: String,
    catalog: ListProfilesResponse,
    preferences: UiPreferences,
    beforeIntent: TargetOperationIntentSnapshot,
) {
    private val pendingFile = File(context.noBackupFilesDir, "netpilot-target-intent/intent.pb")
    private val draftFile = File(context.noBackupFilesDir, "netpilot-rule-drafts/documents.pb")
    private val directory: File
    private val manifest: JSONObject
    private val originals = linkedMapOf<String, ByteArray>()
    private val typedMetadata = JSONObject()
    private val fixedCalls = JSONObject()
    private val originalProfileIDs = catalog.profilesList.map { it.id }.toSet()
    private var savedProfile: String? = null
    private val draftBefore: JSONObject
    private val beforeIntentSnapshot = beforeIntent.toByteArray()
    private val beforeIntentDisk: ByteArray?
    private val requiresUIRawCapture = mode in setOf("temporary_ui", "persistent_ui")
    private val capture: OwnedIntentDiskCapture?
    private var ownedProfile: String? = null
    private var closed = false

    init {
        require(Regex("[0-9a-f]{32}").matches(run) && Regex("[0-9a-f]{16}").matches(targetLabRun))
        require(mode in setOf("temporary_ui", "persistent_ui", "temporary_api_expiry", "temporary_api_comparison"))
        check(!beforeIntent.hasIntent() && beforeIntent.revision.isNotBlank())
        val parent = File(context.noBackupFilesDir, "preserved-target-repair")
        check(parent.isDirectory || parent.mkdirs())
        directory = File(parent, run)
        check(!directory.exists() && directory.mkdir() && directory.canonicalFile.parentFile == parent.canonicalFile)
        Os.chmod(directory.path, 0x1c0)
        draftBefore = sentinel(draftFile, 16L * 1024 * 1024)
        beforeIntentDisk = readIntentDisk()
        manifest = JSONObject().put("schema", "netpilot.preserved-target-repair.manifest.v1")
            .put("run", run).put("targetLabRun", targetLabRun).put("mode", mode)
            .put("rawIntentCaptureRequired", requiresUIRawCapture)
            .put("controlSchemaFingerprint", SchemaMetadata.SCHEMA_FINGERPRINT)
            .put("baseline", JSONObject().put("catalog", original("baseline-catalog.pb", catalog.toByteArray(), "production-typed-catalog-read"))
                .put("preferences", original("baseline-preferences.pb", preferences.toByteArray(), "production-typed-preferences-read"))
                .put("intentSnapshot", original("baseline-intent-snapshot.pb", beforeIntent.toByteArray(), "independent-intent-store-read"))
                .put("intentFile", diskOriginal("baseline-intent-disk.pb", beforeIntentDisk))
                .put("ruleDraftFile", draftBefore))
            .put("rawIntentCaptureValidated", false).put("nativeTerminalJoinChecked", false)
            .put("SQLiteCensusChecked", false).put("wholeRetentionPassed", false)
        save()
        // Only actual UI writes need the passive disk observer. API expiry must leave
        // this global slot unchanged and never creates an observer or a product path.
        capture = if (requiresUIRawCapture) {
            check(pendingFile.parentFile!!.isDirectory)
            OwnedIntentDiskCapture(pendingFile)
        } else null
    }

    fun startWatching() { capture?.startWatching() }

    fun retainLoadedFixture(bytes: ByteArray, expectedSHA256: String) {
        check(!manifest.has("fixtureOriginal") && bytes.size in 1..256 * 1024 &&
            Regex("[0-9a-f]{64}").matches(expectedSHA256) && sha(bytes) == expectedSHA256) {
            "actual loaded fixture bytes changed before preservation"
        }
        manifest.put("fixtureOriginal", original("fixture-original.json", bytes, "actual-loaded-fixture-file-bytes")); save()
    }

    /** Called after original Stop/Delete and the final report file write, including failed runs. */
    fun retainFinalOuterReport(bytes: ByteArray) {
        check(closed && !manifest.has("finalOuterReport") && bytes.isNotEmpty())
        manifest.put("finalOuterReport", original("final-outer-report.json", bytes, "actual-final-outer-report-file-bytes")); save()
    }

    fun saveCallArguments(sourceName: String, yaml: String) {
        check(!fixedCalls.has("fixture_save"))
        fixedCalls.put("fixture_save", JSONObject().put("origin", "actual-test-client-call-arguments")
            .put("clientMethod", "saveProfile").put("sourceName", sourceName)
            .put("yaml", original("fixture-save-call.yaml", yaml.toByteArray(Charsets.UTF_8), "actual-test-client-call-argument")))
        manifest.put("fixedCoreCalls", fixedCalls); save()
    }

    fun policyCallArguments(profile: String, custom: UpsertCustomRoutingPolicyCommand) {
        check(!fixedCalls.has("fixture_policy") && profile == checkNotNull(savedProfile))
        fixedCalls.put("fixture_policy", JSONObject().put("origin", "actual-test-client-call-arguments")
            .put("clientMethod", "upsertCustomRoutingPolicy").put("profileId", profile)
            .put("argumentType", "UpsertCustomRoutingPolicyCommand")
            .put("argument", original("fixture-policy-argument.pb", custom.toByteArray(), "actual-test-client-call-argument")))
        manifest.put("fixedCoreCalls", fixedCalls); save()
    }

    /** This exact envelope already exists at the normal Delete call site, before any uncertain send. */
    fun retainDeleteRequest(request: RequestEnvelope) {
        check(!fixedCalls.has("fixture_delete") && request.hasExecute() && request.execute.hasDeleteProfile() &&
            request.hasMutationRef() && request.mutationRef.operation == Operation.OPERATION_DELETE_PROFILE &&
            request.execute.deleteProfile.profileId == checkNotNull(ownedProfile))
        fixedCalls.put("fixture_delete", JSONObject().put("origin", "actual-retained-test-client-request")
            .put("requestType", "RequestEnvelope")
            .put("request", original("fixture-delete-request.pb", request.toByteArray(), "actual-retained-test-client-request-envelope")))
        manifest.put("fixedCoreCalls", fixedCalls); save()
    }

    fun coreOutcome(role: String, responseType: String, response: com.google.protobuf.MessageLite, mutation: MutationReceipt) {
        val expected = when (role) {
            "fixture_save" -> Operation.OPERATION_SAVE_PROFILE
            "fixture_policy" -> Operation.OPERATION_UPSERT_RUNTIME_POLICY
            "fixture_delete" -> Operation.OPERATION_DELETE_PROFILE
            else -> error("unknown fixed Core role")
        }
        check(fixedCalls.has(role) && mutation.hasRef() && mutation.ref.operation == expected &&
            mutation.state == MutationState.MUTATION_STATE_COMMITTED && mutation.hasStateVersion())
        when (role) {
            "fixture_save" -> {
                check(response is SaveProfileResponse && response.mutation == mutation && response.profileId.isNotBlank() &&
                    response.profileId !in originalProfileIDs && savedProfile == null)
                savedProfile = response.profileId
            }
            "fixture_policy" -> check(response is RuntimeMutationResponse && response.mutation == mutation && response.profileId == savedProfile)
            "fixture_delete" -> check(response is DeleteProfileResponse && response.mutation == mutation && response.profileId == savedProfile)
        }
        val call = fixedCalls.getJSONObject(role)
        check(!call.has("response"))
        call.put("responseType", responseType).put("response", original("$role-response.pb", response.toByteArray(),
            "actual-test-client-typed-response-not-wire-envelope"))
            .put("mutation", original("$role-mutation.pb", mutation.toByteArray(), "actual-test-client-typed-mutation-receipt"))
        manifest.put("fixedCoreCalls", fixedCalls); save()
    }

    fun bindFixture(profile: String, sourceName: String, yaml: String, summary: ProfileSummary, runtimeConfig: RuntimeConfigResponse,
        target: RuntimeTargetIdentity) {
        check(ownedProfile == null && profile == summary.id && profile.isNotBlank() && profile == savedProfile)
        ownedProfile = profile
        manifest.put("ownedFixture", JSONObject().put("profileId", profile).put("sourceName", sourceName)
            .put("sourceSha256", summary.contentSha256).put("sourceBytes", summary.contentSizeBytes)
            .put("yaml", original("owned-fixture.yaml", yaml.toByteArray(Charsets.UTF_8), "actual-test-fixture-input"))
            .put("policySnapshot", original("owned-policy.pb", runtimeConfig.routingPolicy.toByteArray(), "production-typed-policy-read"))
            .put("runtimeConfigSnapshot", original("owned-runtime-config.pb", runtimeConfig.toByteArray(), "production-typed-runtime-config-read")))
            .put("typedTarget", original("owned-target.pb", target.toByteArray(), "actual-fixture-target"))
        save()
    }

    /** An independent production store read, not decoded/reconstructed from captured disk bytes. */
    fun observeTypedIntent(intent: TargetOperationIntent) {
        check(!closed && requiresUIRawCapture) { "API-only repair never claims a UI pending lifecycle" }
        val kind = when {
            intent.hasVerification() -> "verification"
            mode == "temporary_ui" && intent.hasTemporaryRouteApply() -> "apply"
            mode == "temporary_ui" && intent.hasTemporaryRouteRevoke() -> "revoke"
            mode == "persistent_ui" && intent.hasPersistentRepairApply() -> "apply"
            mode == "persistent_ui" && intent.hasPersistentRepairRevoke() -> "revoke"
            else -> error("foreign UI pending operation; do not acknowledge or substitute it")
        }
        val profile = when {
            intent.hasVerification() -> intent.verification.profileId
            intent.hasTemporaryRouteApply() -> intent.temporaryRouteApply.command.profileId
            intent.hasTemporaryRouteRevoke() -> intent.temporaryRouteRevoke.command.profileId
            intent.hasPersistentRepairApply() -> intent.persistentRepairApply.command.profileId
            else -> intent.persistentRepairRevoke.command.profileId
        }
        check(profile == checkNotNull(ownedProfile)) { "typed UI pending belongs to another fixture" }
        val raw = intent.toByteArray() // Exact production typed value, including its ID/time; never called an original wire envelope.
        check(raw.size in 1..40 * 1024)
        originals[kind]?.let { check(it.contentEquals(raw)) { "one UI lifecycle acquired another intent identity" }; return }
        originals[kind] = raw.copyOf()
        typedMetadata.put(kind, original("typed-$kind-intent.pb", raw, "independent-intent-store-read"))
        manifest.put("uiOriginals", typedMetadata); save()
    }

    /** Original exchange arrays are copied as such, not rebuilt from late command IDs. */
    fun retainedFlowEvidence(result: JSONObject) {
        manifest.put("flowObserverReport", original("flow-observer-report.json", result.toString().toByteArray(),
            "actual-flow-observer-report-not-original-wire"))
        val retained = JSONObject()
        for (key in listOf("exchanges", "scoped_preparation_exchanges")) {
            result.optJSONArray(key)?.let { retained.put(key, it) }
        }
        manifest.put("testClientRetainedExchanges", original("retained-test-exchanges.json", retained.toString().toByteArray(),
            "actual-retained-test-client-exchanges"))
        if (!requiresUIRawCapture) {
            manifest.put("observationKind", "actual-test-client-API-native-no-UI-intent"); save()
            return
        }
        val observed = JSONObject()
        for (key in listOf("ui_scoped_verification_request_protobuf_base64", "ui_scoped_verification_response_protobuf_base64",
            "ui_original_persistent_apply_protobuf_base64", "ui_original_persistent_revoke_protobuf_base64",
            "ui_persistent_installed_record_protobuf_base64", "ui_persistent_revoked_record_protobuf_base64",
            "ui_scoped_record_protobuf_base64", "ui_native_comparison_json_raw")) {
            if (result.has(key)) observed.put(key, result.get(key))
        }
        manifest.put("uiObservedResults", original("ui-observed-results.json", observed.toString().toByteArray(),
            "actual-ui-intent-ticket-native-observations-not-original-wire")); save()
    }

    /** No lease extension, wait, replay, fallback, or missing-record synthesis is performed. */
    fun close(afterSnapshot: TargetOperationIntentSnapshot?): JSONObject {
        check(!closed); closed = true
        if (!requiresUIRawCapture) return closeAPI(afterSnapshot)
        val observer = checkNotNull(capture)
        val currentSeen = observer.containsCurrentBytes()
        val rows = observer.finish()
        val records = JSONArray()
        for ((index, row) in rows.withIndex()) {
            records.put(original("intent-capture-$index-${row.first}.pb", row.second, "original-disk-envelope").put("ordinal", index))
            manifest.put("intentCaptureRecords", records); save()
        }
        manifest.put("intentCaptureRecords", records).put("uiOriginals", typedMetadata)
            .put("afterIntentSnapshotKnown", afterSnapshot != null)
            .put("afterIntentFile", diskOriginal("after-intent-disk.pb"))
            .put("finalRuleDraftFile", sentinel(draftFile, 16L * 1024 * 1024))
            .put("rawCaptureFailureObserved", observer.failureObserved()).put("finalDiskObservedBeforeClose", currentSeen)
        afterSnapshot?.let { manifest.put("afterIntentSnapshot", original("after-intent-snapshot.pb", it.toByteArray(), "independent-intent-store-read")) }
        save() // Always preserve partial originals before rejecting.
        check(!observer.failureObserved() && currentSeen && rows.size == 6 && originals.keys == setOf("verification", "apply", "revoke")) {
            "original six-record UI chain or independent typed originals are incomplete"
        }
        check(afterSnapshot != null && !afterSnapshot.hasIntent() && pendingFile.isFile && rows.last().second.contentEquals(pendingFile.readBytes())) {
            "last captured disk envelope does not equal the actual final empty slot"
        }
        check(manifest.getJSONObject("finalRuleDraftFile").toString() == draftBefore.toString()) {
            "original draft file sentinel changed; no absence/empty or owned-document exception"
        }
        return JSONObject().put("run", manifest.getString("run")).put("targetLabRun", manifest.getString("targetLabRun"))
            .put("mode", mode).put("relativeManifest", "preserved-target-repair/${manifest.getString("run")}/manifest.json")
            .put("rawIntentCaptureRequired", true)
            .put("captureCount", rows.size).put("typedOriginalCount", originals.size)
            .put("rawCaptureBytesSaved", true).put("rawIntentCaptureValidated", false)
            .put("wholeRetentionPassed", false)
    }

    /** No UI lifecycle occurs here: preserve both the actual slot bytes and its typed revision exactly. */
    private fun closeAPI(afterSnapshot: TargetOperationIntentSnapshot?): JSONObject {
        val afterDisk = readIntentDisk()
        manifest.put("intentCaptureRecords", JSONArray()).put("uiOriginals", JSONObject())
            .put("afterIntentSnapshotKnown", afterSnapshot != null)
            .put("afterIntentFile", diskOriginal("after-intent-disk.pb", afterDisk))
            .put("finalRuleDraftFile", sentinel(draftFile, 16L * 1024 * 1024))
        afterSnapshot?.let { manifest.put("afterIntentSnapshot", original("after-intent-snapshot.pb", it.toByteArray(), "independent-intent-store-read")) }
        save() // Preserve mismatching or incomplete originals before rejecting; never synthesize a UI chain.
        check(afterSnapshot != null && !afterSnapshot.hasIntent() && afterSnapshot.toByteArray().contentEquals(beforeIntentSnapshot)) {
            "API-only repair changed the global target-intent typed snapshot or revision"
        }
        check(if (beforeIntentDisk == null) afterDisk == null else afterDisk != null && beforeIntentDisk.contentEquals(afterDisk)) {
            "API-only repair changed the original target-intent file presence or bytes"
        }
        check(manifest.getJSONObject("finalRuleDraftFile").toString() == draftBefore.toString()) {
            "original draft file sentinel changed; no absence/empty or owned-document exception"
        }
        return JSONObject().put("run", manifest.getString("run")).put("targetLabRun", manifest.getString("targetLabRun"))
            .put("mode", mode).put("relativeManifest", "preserved-target-repair/${manifest.getString("run")}/manifest.json")
            .put("rawIntentCaptureRequired", false).put("captureCount", 0).put("typedOriginalCount", 0)
            .put("rawCaptureBytesSaved", false).put("targetIntentUnchanged", true)
            .put("rawIntentCaptureValidated", false).put("wholeRetentionPassed", false)
    }

    private fun readIntentDisk(): ByteArray? = if (!pendingFile.exists()) null else {
        check(pendingFile.isFile && pendingFile.length() in 40..40L * 1024)
        pendingFile.readBytes()
    }
    private fun diskOriginal(name: String, bytes: ByteArray? = readIntentDisk()): JSONObject =
        if (bytes == null) JSONObject().put("state", "absent")
        else original(name, bytes, "original-disk-envelope").put("state", "present")
    private fun sentinel(file: File, maximum: Long): JSONObject {
        if (!file.exists()) return JSONObject().put("state", "absent")
        check(file.isFile && file.length() in 0..maximum)
        val bytes = file.readBytes()
        return JSONObject().put("state", "present").put("size_bytes", bytes.size).put("content_sha256", sha(bytes))
    }
    private fun original(name: String, raw: ByteArray, origin: String): JSONObject {
        check(Regex("[A-Za-z0-9_.-]+").matches(name) && raw.size <= 2 * 1024 * 1024)
        val target = File(directory, name)
        check(!target.exists() && target.createNewFile()); Os.chmod(target.path, 0x180)
        FileOutputStream(target).use { it.write(raw); it.fd.sync() }
        return JSONObject().put("name", name).put("sha256", sha(raw)).put("bytes", raw.size).put("origin", origin)
    }
    private fun save() {
        val bytes = manifest.toString(2).toByteArray()
        check(bytes.size <= 2 * 1024 * 1024)
        val pending = File(directory, "manifest.json.next")
        check(!pending.exists() && pending.createNewFile()); Os.chmod(pending.path, 0x180)
        FileOutputStream(pending).use { it.write(bytes); it.fd.sync() }
        check(pending.renameTo(File(directory, "manifest.json")))
    }
    private fun sha(raw: ByteArray) = MessageDigest.getInstance("SHA-256").digest(raw).joinToString("") { "%02x".format(it.toInt() and 255) }
}
