package app.netpilot.android

import android.content.Context
import android.content.ContextWrapper
import android.content.SharedPreferences
import android.net.Uri
import android.os.Build
import android.os.Bundle
import android.os.SystemClock
import android.provider.MediaStore
import android.util.Base64
import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
import app.netpilot.contract.v1.*
import java.io.File
import java.io.FileOutputStream
import java.security.MessageDigest
import org.json.JSONArray
import org.json.JSONObject
import org.junit.Assert.*
import org.junit.Assume.assumeTrue
import org.junit.Test
import org.junit.runner.RunWith

/** A separate preserved-data SAF journey. No VPN Start/Stop, mock picker or simulated callback. */
@RunWith(AndroidJUnit4::class)
class PreservedSafUserJourneyInstrumentedTest {
    private val ins get() = InstrumentationRegistry.getInstrumentation()
    private val context get() = ins.targetContext.applicationContext
    private val run get() = checkNotNull(InstrumentationRegistry.getArguments().getString("netpilotPreservedSafRun"))
        .also { check(Regex("[0-9a-f]{32}").matches(it)) }
    private val core get() = CoreControlV1ConnectedTestClient(context)
    private val host get() = ProductionControlV1ConnectedTestClient(context)
    private lateinit var directory: File
    private val evidence = JSONObject().put("schema", "netpilot.preserved-saf-ui.v1")
    private val checkpoints = JSONArray()
    private val uiProof = OwnedSafUiMutationProof()
    private lateinit var stopped: OwnedStoppedFixtureCustody
    private lateinit var preferences: UiPreferences
    private lateinit var profiles: OwnedDailyUseProfiles
    private lateinit var originalCatalog: ListProfilesResponse
    private lateinit var knownCatalog: ListProfilesResponse
    private lateinit var originalLifecycles: Map<String, GetProfileLifecycleResponse>
    private lateinit var originalGrantSlots: Map<String, List<EnhancementGrantSlot>>
    private lateinit var originalDocuments: Map<String, ByteArray?>
    private val ownedProfiles = mutableListOf<String>()
    private lateinit var driver: OwnedSafUiDriver
    private var activityOutcomeUnknown = false

    @Test
    fun realPickerImportDuplicateBackupRestoreAndBothDiagnosticExportsPreserveOriginals() {
        assumeTrue("explicit preserved SAF physical run only",
            InstrumentationRegistry.getArguments().getString("netpilotPreservedSafUi") == "true")
        check(Build.VERSION.SDK_INT == 29) { "this initial provider selector is audited for API29 only" }
        check(InstrumentationRegistry.getArguments().getString("netpilotSafControlledQuietPeriod") == "true")
        val originalStatus = host.tunnelStatus(); val originalPending = host.readTargetIntentSnapshot()
        stopped = OwnedStoppedFixtureCustody(originalStatus, originalPending)
        preferences = host.uiPreferences().toBuilder().clearGeneration().build()
        originalCatalog = catalog(); knownCatalog = originalCatalog
        // This constructor proves natural Delete fallback BEFORE evidence/doc/UI writes.
        profiles = OwnedDailyUseProfiles(originalCatalog.activeProfileId, originalCatalog.profilesList)
        check(originalCatalog.profilesCount + 3 <= 256) { "no capacity for complete owned journey" }
        originalLifecycles = originalCatalog.profilesList.associate { it.id to lifecycle(it.id) }
        originalGrantSlots = originalCatalog.profilesList.associate { it.id to grantSlots(it.id) }
        originalDocuments = listOf("netpilot-target-intent/intent.pb", "netpilot-rule-drafts/documents.pb")
            .associateWith(::documentBytes)
        requireQuietOriginals()
        check(journal().all { it.state in setOf(MutationState.MUTATION_STATE_COMMITTED,
            MutationState.MUTATION_STATE_REJECTED_TERMINAL, MutationState.MUTATION_STATE_EXPIRED,
            MutationState.MUTATION_STATE_OUTCOME_EVICTED) })
        check(AndroidNetpilotActivityRequestProcessRuntime.acquire().broker.snapshot().none { it.state == AndroidActivityRequestState.Pending })
        directory = File(context.noBackupFilesDir, "preserved-saf/$run")
        check(!directory.exists() && directory.mkdirs())
        evidence.put("run", run).put("originalProfileCount", originalCatalog.profilesCount)
            .put("wholeRetentionPassed", false).put("wholeProductAccepted", false)
        putProto("original-catalog.pb", originalCatalog, "actual-production-typed-read")
        driver = OwnedSafUiDriver(ins)
        var primary: Throwable? = null
        try {
            driver.launch(); driver.clickId("netpilot.nav.profiles")
            val yaml = "# preserved-saf-$run\nproxies: []\nproxy-groups: []\nrules: []\n"
            val content = yaml.toByteArray(Charsets.UTF_8)
            val input = FullPhysicalUiFixtureDocuments.publish(context, yaml.toCharArray())
            val inputIdentity = JSONObject().put("uri", input.uri.toString()).put("name", input.displayName)
                .put("bytes", content.size).put("sha256", fingerprint(content))
            evidence.put("inputDocument", inputIdentity); save()
            requireInputDocument(input, content)

            val beforeCancel = catalog(); val journalBeforeCancel = journal()
            val cancelIDs = activityIDs(AndroidActivityRequestOperation.PickProfileFile)
            activityOutcomeUnknown = true; driver.openFileSource(); driver.cancelPicker()
            awaitActivity(cancelIDs, AndroidActivityRequestOperation.PickProfileFile) { receipt ->
                check(receipt.state == AndroidActivityRequestState.Cancelled && receipt.terminalOutcome is AndroidActivityRequestTerminalOutcome.Cancelled)
            }
            activityOutcomeUnknown = false
            assertEquals(beforeCancel, catalog()); assertEquals(journalBeforeCancel, journal())
            checkpoint("real_provider_picker_cancel_zero_configuration_write")

            pickInput(input, content); driver.clickId("netpilot.import_preview.cancel")
            driver.absentId("netpilot.import_preview.confirm")
            assertEquals(beforeCancel, catalog()); assertEquals(journalBeforeCancel, journal())
            checkpoint("real_file_preview_cancel_zero_configuration_write")

            val primaryName = "saf-$run-import"
            pickInput(input, content); driver.setTextId("netpilot.import_preview.profile_name", primaryName)
            val first = uiCreate("import", expectedSave(primaryName, content)) {
                driver.clickId("netpilot.import_preview.confirm")
            }
            rememberCreated(first, primaryName, fingerprint(content))
            checkpoint("actual_UI_import_confirm_original_Core_receipt_and_profile")

            // Existing-active reuse is deliberately read-only in HomeProfileActions.
            val beforeReuse = catalog(); val refsBeforeReuse = journal()
            pickInput(input, content); driver.clickId("netpilot.import_preview.use_existing")
            driver.absentId("netpilot.import_preview.use_existing")
            assertEquals(beforeReuse, catalog()); assertEquals(refsBeforeReuse, journal())
            checkpoint("duplicate_uses_existing_active_profile_without_save_or_activation")

            pickInput(input, content); driver.setTextId("netpilot.import_preview.profile_name", primaryName)
            val beforeBadName = catalog(); val refsBeforeBadName = journal()
            driver.clickId("netpilot.import_preview.save_copy")
            driver.expectText("副本名称需要与已有配置不同。", "Choose a different name for the copy.")
            // Name rejection stays in the same preview; no new mutation may appear.
            check(!uiProof.outcomeUnknown); assertEquals(beforeBadName, catalog()); assertEquals(refsBeforeBadName, journal())
            driver.setTextId("netpilot.import_preview.profile_name", "saf-$run-copy")
            val copy = uiCreate("copy", expectedSave("saf-$run-copy", content)) {
                driver.clickId("netpilot.import_preview.save_copy")
            }
            rememberCreated(copy, "saf-$run-copy", fingerprint(content))
            checkpoint("same_name_copy_rejected_different_name_copy_confirmed")

            val copiedRuntime = runtime(copy)
            val copiedScope = scope(copy)
            driver.clickId("netpilot.nav.profiles"); driver.clickId("netpilot.config.maintain_profile")
            driver.clickText("备份", "Backups")
            val backup = exportOwned("backup", expectedPrefix = "netpilot-backup-") {
                driver.clickText("导出备份", "Export backup")
                driver.clickText("选择保存位置", "Choose location")
            }
            JSONObject(backup.bytes.toString(Charsets.UTF_8)) // The actual portable file, not a YAML surrogate.
            checkpoint("real_SAF_backup_export_exact_callback_file_readback")

            val backupPickerIDs = activityIDs(AndroidActivityRequestOperation.PickProfileFile)
            activityOutcomeUnknown = true; driver.clickText("从备份恢复", "Restore backup")
            val pickedBackup = selectFile(FullPhysicalUiPublishedDocument(backup.callback, backup.displayName), backup.bytes, backupPickerIDs)
            driver.clickText("创建一份新配置", "Create a new configuration")
            val update = ProfileUpdateCommand.newBuilder().setKind(ProfileUpdateKind.PROFILE_UPDATE_KIND_BACKUP)
                .setContentDescriptor(pickedBackup.contentLease.descriptor).build()
            val restored = uiCreate("restore-as-new", ExecuteRequest.newBuilder().setApplyProfileUpdate(
                ApplyProfileUpdateRequest.newBuilder().setCommand(update)).build()) {
                driver.clickText("确认应用", "Apply")
            }
            rememberCreated(restored, "saf-$run-copy", fingerprint(content))
            assertRestored(restored, yaml, copiedRuntime, copiedScope)
            deleteKnownExport(backup)
            checkpoint("real_backup_picker_restore_new_owned_profile_preserves_full_settings")
            driver.backAppPage()

            for (level in listOf("summary", "full_connection_evidence")) {
                driver.openDiagnostics()
                val exported = exportOwned(level, "netpilot-diagnostics-") {
                    driver.clickId("netpilot.diagnostics.export_diagnostics")
                    driver.clickId("netpilot.diagnostics.export.$level")
                }
                val report = exported.bytes.toString(Charsets.UTF_8)
                check(report.startsWith("NetPilot diagnostics\n") && report.contains("\ndiagnostics_export_evidence_level=$level\n"))
                val full = level == "full_connection_evidence"
                check(report.contains("\ndiagnostics_export_domains_included=$full\n") &&
                    report.contains("\ndiagnostics_export_profile_source_identifiers_included=$full\n") &&
                    report.contains("\ndiagnostics_export_url_query_included=false\n") &&
                    report.contains("\ndiagnostics_export_tunnel_session_opaque_tokens_included=false\n"))
                if (!full) check(!report.contains("saf-$run-copy"))
                deleteKnownExport(exported)
                checkpoint("real_SAF_diagnostics_${level}_scope_and_exact_file_cleanup")
            }

            requireQuietOriginals(); check(!uiProof.outcomeUnknown && !activityOutcomeUnknown)
            deleteOwnedProfiles()
            requireInputDocument(input, content)
            FullPhysicalUiFixtureDocuments.deleteExactAndConfirm(context, input.uri)
            requireQuietOriginals(); val finalCatalog = catalog(); profiles.complete(finalCatalog.activeProfileId, finalCatalog.profilesList)
            evidence.put("cleanupVerified", true).put("externalCoherentRetentionStillRequired", true)
            checkpoint("original_profiles_history_preferences_documents_and_selection_preserved")
        } catch (failure: Throwable) {
            primary = failure
            evidence.put("failureClass", failure.javaClass.name).put("cleanupReplayedAfterFailure", false)
            // No automatic Stop, Delete, re-upload, re-initializer or second mutation on failure.
            throw failure
        } finally {
            evidence.put("coreOutcomeUnknown", uiProof.outcomeUnknown).put("activityOutcomeUnknown", activityOutcomeUnknown)
                .put("testCompleted", primary == null).put("checkpoints", checkpoints)
            try { save() } catch (evidenceFailure: Throwable) {
                if (primary != null) primary.addSuppressed(evidenceFailure) else throw evidenceFailure
            }
        }
    }

    private fun fingerprint(bytes: ByteArray) = "sha256:" + MessageDigest.getInstance("SHA-256").digest(bytes)
        .joinToString("") { "%02x".format(it.toInt() and 255) }
    private fun save() {
        val file = File(directory, "manifest.json"); val temp = File(directory, ".manifest.tmp")
        FileOutputStream(temp).use { it.write(evidence.toString().toByteArray(Charsets.UTF_8)); it.fd.sync() }
        android.system.Os.chmod(temp.path, 0x180); android.system.Os.rename(temp.path, file.path)
    }
    private fun putProto(name: String, value: com.google.protobuf.MessageLite, origin: String) {
        val raw = value.toByteArray(); val file = File(directory, name)
        FileOutputStream(file).use { it.write(raw); it.fd.sync() }; android.system.Os.chmod(file.path, 0x180)
        evidence.put(name, JSONObject().put("name", name).put("bytes", raw.size).put("sha256", fingerprint(raw)).put("origin", origin))
    }
    private fun checkpoint(name: String) {
        requireQuietOriginals(); checkpoints.put(name); evidence.put("stage", name); save()
        ins.sendStatus(0, Bundle().apply { putString("netpilot_preserved_saf_stage", name) })
    }
    private fun catalog() = core.listProfiles(ListProfilesRequest.newBuilder().setPageSize(256).build()).also {
        check(it.nextPageToken.isEmpty() && it.profilesCount > 0)
    }
    private fun lifecycle(id: String) = core.execute(core.readEnvelope(ExecuteRequest.newBuilder().setGetProfileLifecycle(
        GetProfileLifecycleRequest.newBuilder().setProfileId(id)).build())).getProfileLifecycle
    private fun runtime(id: String) = core.execute(core.readEnvelope(ExecuteRequest.newBuilder().setGetRuntimeConfig(
        RuntimeConfigRequest.newBuilder().setProfileId(id).setObservationLimit(1).setMetricSampleLimit(1).setChangeHistoryLimit(1)).build())).getRuntimeConfig
    private fun scope(id: String) = core.execute(core.readEnvelope(ExecuteRequest.newBuilder().setGetAppVpnScope(
        GetAppVpnScopeRequest.newBuilder().setProfileId(id)).build())).getAppVpnScope.scope
    private fun grantSlots(id: String) = core.execute(core.readEnvelope(ExecuteRequest.newBuilder().setReadEnhancementGrants(
        ReadEnhancementGrantsRequest.newBuilder().setProfileId(id)).build())).readEnhancementGrants.slotsList
    private fun documentBytes(relative: String): ByteArray? {
        val file = File(context.noBackupFilesDir, relative)
        if (!file.exists()) return null
        check(file.isFile && file.length() in 0..(16L * 1024 * 1024)); return file.readBytes()
    }
    private fun requireQuietOriginals() {
        stopped.beforeStart(host.tunnelStatus(), host.readTargetIntentSnapshot())
        val worker = AndroidNetpilotTunnelNativeWorker.state()
        check(AndroidVpnProcessController.activeService == null && AndroidVpnProcessController.dataPlaneEvidenceBundle()?.resources == null &&
            AndroidVpnProcessController.nativeRuntimeResourceEvidence() == null && !worker.operationActive &&
            worker.acceptedOperationCount.toLong() == 0L && !worker.restartRequired)
        check(host.uiPreferences().toBuilder().clearGeneration().build() == preferences)
        originalLifecycles.forEach { (id, value) -> check(lifecycle(id) == value) }
        originalGrantSlots.forEach { (id, value) -> check(grantSlots(id) == value) }
        originalDocuments.forEach { (path, old) ->
            val current = documentBytes(path); check(if (old == null) current == null else current != null && old.contentEquals(current))
        }
    }
    private fun journal(): List<MutationReceipt> {
        val rows = mutableListOf<MutationReceipt>(); val seen = mutableSetOf<String>(); var token = ""; var version: StateVersion? = null
        repeat(64) {
            val page = core.listMutations(ListMutationsRequest.newBuilder().setPageSize(256).setPageToken(token).build())
            check(page.hasSnapshotVersion()); version?.let { check(it == page.snapshotVersion) }; version = page.snapshotVersion
            rows += page.mutationsList; check(rows.map { it.ref.logicalId }.distinct().size == rows.size)
            token = page.nextPageToken
            if (token.isEmpty()) return rows
            check(seen.add(token)) { "cyclic journal page token" }
        }
        error("complete bounded journal unavailable; do not adopt a partial admission set")
    }
    private fun expectedSave(name: String, bytes: ByteArray) = ExecuteRequest.newBuilder().setSaveProfile(
        SaveProfileRequest.newBuilder().setSourceName(name).setContentDescriptor(ProfileContentDescriptor.newBuilder()
            .setContentSizeBytes(bytes.size.toLong()).setContentSha256(fingerprint(bytes)))
            .setInitialRoutingPolicy(InitialRoutingPolicySelection.newBuilder().setBuiltIn(SelectBuiltInPolicyCommand.newBuilder()
                .setRef(BuiltInPolicyRef.newBuilder().setId("smart-balanced-v1").setVersion(2))
                .setExpectedProfileContentSha256(fingerprint(bytes))))).build()
    private fun uiCreate(role: String, expected: ExecuteRequest, click: () -> Unit): String {
        requireQuietOriginals(); check(catalog() == knownCatalog && !activityOutcomeUnknown)
        putProto("$role-expected-arguments.pb", expected, "expected-UI-input-arguments-not-original-wire")
        uiProof.begin(expected, journal()); click()
        val end = SystemClock.elapsedRealtime() + 15_000
        while (SystemClock.elapsedRealtime() < end) {
            val receipt = uiProof.committedCandidate(journal())
            if (receipt != null) {
                val query = core.queryMutation(QueryMutationRequest.newBuilder().setRef(receipt.ref).build())
                val id = uiProof.acknowledge(query)
                putProto("$role-actual-Core-receipt.pb", receipt, "actual-Core-journal-read")
                putProto("$role-original-ref-query.pb", query, "production-query-original-committed-ref")
                return id
            }
            SystemClock.sleep(100)
        }
        error("UI Core outcome unknown; retain objects and do not repeat or clean up")
    }
    private fun rememberCreated(id: String, source: String, sha: String) {
        check(id !in originalCatalog.profilesList.map { it.id } && id !in ownedProfiles)
        val actual = catalog(); check(actual.activeProfileId == id)
        val row = actual.profilesList.single { it.id == id }; check(row.sourceName == source && row.contentSha256 == sha)
        profiles.register(id, sha, actual.activeProfileId, actual.profilesList); ownedProfiles += id; knownCatalog = actual
    }
    private fun activityIDs(operation: AndroidActivityRequestOperation) = AndroidNetpilotActivityRequestProcessRuntime.acquire().broker.snapshot()
        .filter { it.ref.operation == operation }.map { it.ref.logicalID }.toSet()
    private fun awaitActivity(before: Set<String>, operation: AndroidActivityRequestOperation, verify: (AndroidActivityRequestReceipt) -> Unit): AndroidActivityRequestReceipt {
        val end = SystemClock.elapsedRealtime() + 180_000
        while (SystemClock.elapsedRealtime() < end) {
            val rows = AndroidNetpilotActivityRequestProcessRuntime.acquire().broker.snapshot().filter { it.ref.operation == operation && it.ref.logicalID !in before }
            check(rows.size <= 1) { "one gesture admitted multiple Activity requests" }
            rows.singleOrNull()?.takeIf { it.state != AndroidActivityRequestState.Pending }?.let { verify(it); return it }
            SystemClock.sleep(100)
        }
        error("original Activity outcome unknown; do not repeat picker/export")
    }
    private fun pickInput(document: FullPhysicalUiPublishedDocument, bytes: ByteArray) {
        val before = activityIDs(AndroidActivityRequestOperation.PickProfileFile)
        activityOutcomeUnknown = true; driver.openFileSource(); selectFile(document, bytes, before)
    }
    private fun selectFile(document: FullPhysicalUiPublishedDocument, bytes: ByteArray, before: Set<String>): AndroidPickedProfileFileActivityResult {
        val pendingEnd = SystemClock.elapsedRealtime() + 15_000
        var original: AndroidActivityRequestReceipt? = null
        while (SystemClock.elapsedRealtime() < pendingEnd && original == null) {
            val rows = AndroidNetpilotActivityRequestProcessRuntime.acquire().broker.snapshot()
                .filter { it.ref.operation == AndroidActivityRequestOperation.PickProfileFile && it.ref.logicalID !in before }
            check(rows.size <= 1)
            original = rows.singleOrNull()?.also { check(it.state == AndroidActivityRequestState.Pending) }
            if (original == null) SystemClock.sleep(100)
        }
        val pending = checkNotNull(original) { "one original pending picker admission required before selecting" }
        activityOutcomeUnknown = true; driver.pickExact(document.displayName)
        val end = SystemClock.elapsedRealtime() + 15_000
        while (SystemClock.elapsedRealtime() < end) {
            val receipt = AndroidNetpilotActivityRequestProcessRuntime.acquire().broker.snapshot().single { it.ref == pending.ref }
            if (receipt.state != AndroidActivityRequestState.Pending) {
                check(receipt.state == AndroidActivityRequestState.Completed)
                val result = (receipt.terminalOutcome as AndroidActivityRequestTerminalOutcome.ProfileFile).result
                check(result.sourceName == document.displayName && result.contentLease.descriptor.contentSizeBytes == bytes.size.toLong() &&
                    result.contentLease.descriptor.contentSha256 == fingerprint(bytes))
                activityOutcomeUnknown = false; return result
            }
            SystemClock.sleep(100)
        }
        error("original picker outcome unknown")
    }
    private fun requireInputDocument(document: FullPhysicalUiPublishedDocument, expected: ByteArray) {
        check(document.uri.scheme == "content" && document.uri.authority == "media")
        context.contentResolver.query(document.uri, arrayOf(MediaStore.MediaColumns.DISPLAY_NAME, MediaStore.MediaColumns.OWNER_PACKAGE_NAME), null, null, null)?.use {
            check(it.count == 1 && it.moveToFirst() && it.getString(0) == document.displayName && it.getString(1) == context.packageName)
        } ?: error("owned input row unavailable")
        check(readBounded(document.uri, expected.size.toLong()).contentEquals(expected))
    }
    private fun readBounded(uri: Uri, maximum: Long): ByteArray {
        check(maximum in 1..(4L * 1024 * 1024))
        return context.contentResolver.openInputStream(uri)?.use { input ->
            val body = ByteArray(maximum.toInt() + 1); var used = 0
            while (used < body.size) {
                val count = input.read(body, used, body.size - used)
                if (count < 0) break
                check(count > 0); used += count
            }
            check(used.toLong() <= maximum); body.copyOf(used).also { body.fill(0) }
        } ?: error("owned exported file unreadable")
    }
    private class ExportContext(base: Context, run: String, role: String) : ContextWrapper(base) {
        val name = "netpilot_full_physical_ui_documents.saf.$run.$role"
        init { check(Regex("[0-9a-f]{32}").matches(run) && role in setOf("backup", "summary", "full_connection_evidence"))
            check(!File(base.applicationInfo.dataDir, "shared_prefs/$name.xml").exists()) }
        override fun getSharedPreferences(key: String, mode: Int): SharedPreferences =
            baseContext.getSharedPreferences(if (key == "netpilot_full_physical_ui_documents") name else key, mode)
        fun removeCompleted() {
            check(FullPhysicalUiFixtureDocuments.remainingExportCleanupObligationCount(this) == 0 && FullPhysicalUiFixtureDocuments.remainingTrackedExportDocumentCount(this) == 0)
            val values = getSharedPreferences("netpilot_full_physical_ui_documents", MODE_PRIVATE).all
            // The current helper retains its creation-fence kind after completion.
            // These are only our fresh per-run preferences, never the original shared namespace.
            check(values.keys.all { it in setOf("export_attempt_state", "tracked_export_uris", "export_obligation_creation_fence_kind") } &&
                values["export_attempt_state"] == "completed" && (values["tracked_export_uris"] as? Set<*>)?.isEmpty() == true)
            check(baseContext.deleteSharedPreferences(name))
        }
    }
    private data class Exported(val tracking: ExportContext, val callback: Uri, val displayName: String,
        val bytes: ByteArray, val manifest: AndroidActivityDiagnosticsExportManifest, val verified: FullPhysicalUiVerifiedExportDocument)
    private fun exportOwned(role: String, expectedPrefix: String, start: () -> Unit): Exported {
        requireQuietOriginals(); check(!uiProof.outcomeUnknown && !activityOutcomeUnknown)
        val oldCatalog = catalog(); val before = activityIDs(AndroidActivityRequestOperation.ExportDiagnostics)
        val tracking = ExportContext(context, run, role)
        activityOutcomeUnknown = true; start()
        val end = SystemClock.elapsedRealtime() + 15_000
        var pending: AndroidActivityRequestReceipt? = null
        while (SystemClock.elapsedRealtime() < end && pending == null) {
            val rows = AndroidNetpilotActivityRequestProcessRuntime.acquire().broker.snapshot().filter { it.ref.operation == AndroidActivityRequestOperation.ExportDiagnostics && it.ref.logicalID !in before }
            check(rows.size <= 1)
            pending = rows.singleOrNull()?.also { check(it.state == AndroidActivityRequestState.Pending) }?.takeIf { it.diagnosticsExportProgress?.ready == true }
            if (pending == null) SystemClock.sleep(100)
        }
        val request = checkNotNull(pending); val manifest = checkNotNull(request.diagnosticsExportProgress).manifest
        check(manifest.fileName.startsWith(expectedPrefix) && OwnedSafExportNames.accepted(manifest.fileName))
        val baseline = FullPhysicalUiFixtureDocuments.captureExportBaseline(tracking, manifest.fileName)
        FullPhysicalUiFixtureDocuments.registerExportCleanupObligation(tracking, baseline, manifest.contentSizeBytes, manifest.contentSha256)
        driver.saveExact(manifest.fileName)
        val completed = awaitActivity(before, AndroidActivityRequestOperation.ExportDiagnostics) { check(it.ref == request.ref && it.state == AndroidActivityRequestState.Completed) }
        val result = (completed.terminalOutcome as AndroidActivityRequestTerminalOutcome.DiagnosticsExport).result
        check(result.bytesWritten == manifest.contentSizeBytes && result.contentSha256 == manifest.contentSha256)
        val uri = Uri.parse(result.destinationURI)
        FullPhysicalUiFixtureDocuments.recordExportCallbackCleanupObligation(tracking, baseline, uri, manifest.contentSizeBytes, manifest.contentSha256)
        val name = checkNotNull(FullPhysicalUiFixtureDocuments.documentDisplayName(tracking, uri))
        check(FullPhysicalUiFixtureDocuments.providerNameNormalization(manifest.fileName, name) != null)
        val verified = FullPhysicalUiFixtureDocuments.resolveVerifiedCreatedExport(tracking, baseline, uri, name, manifest.contentSizeBytes, manifest.contentSha256)
        FullPhysicalUiFixtureDocuments.bindExportCleanupObligation(tracking, baseline, uri, verified, manifest.contentSizeBytes, manifest.contentSha256)
        FullPhysicalUiFixtureDocuments.registerExportUri(tracking, name, verified.cleanupUri)
        val bytes = readBounded(uri, manifest.contentSizeBytes); check(fingerprint(bytes) == manifest.contentSha256 && bytes.size.toLong() == manifest.contentSizeBytes)
        assertEquals(oldCatalog, catalog()); activityOutcomeUnknown = false
        evidence.put("export-$role", JSONObject().put("actualActivityRef", request.ref.logicalID).put("callback", uri.toString()).put("name", name)
            .put("bytes", bytes.size).put("sha256", fingerprint(bytes)).put("requestOrigin", "actual-production-Activity-broker-manifest-not-wire")); save()
        return Exported(tracking, uri, name, bytes, manifest, verified)
    }
    private fun deleteKnownExport(value: Exported) {
        check(!uiProof.outcomeUnknown && !activityOutcomeUnknown)
        check(fingerprint(readBounded(value.callback, value.manifest.contentSizeBytes)) == value.manifest.contentSha256)
        FullPhysicalUiFixtureDocuments.deleteVerifiedExportAndConfirm(value.tracking, value.verified)
        FullPhysicalUiFixtureDocuments.completeExportCleanupObligation(value.tracking)
        FullPhysicalUiFixtureDocuments.forgetExport(value.tracking, value.displayName, value.verified.cleanupUri)
        value.tracking.removeCompleted(); value.bytes.fill(0)
    }
    private fun assertRestored(id: String, yaml: String, before: RuntimeConfigResponse, expectedScope: AppVpnScope) {
        check(core.getProfileContent(id, fingerprint(yaml.toByteArray())).content == yaml)
        val after = runtime(id)
        fun settings(value: RoutingPolicyBundle) = value.toBuilder().clearProfileId().clearPolicySha256()
            .setRuntimePolicy(value.runtimePolicy.toBuilder().clearProfileId()).build()
        check(settings(before.routingPolicy) == settings(after.routingPolicy))
        check(before.ruleOverlaysList.map { it.toBuilder().clearProfileId().build() } == after.ruleOverlaysList.map { it.toBuilder().clearProfileId().build() })
        check(scope(id) == expectedScope)
    }
    private fun deleteOwnedProfiles() {
        check(!uiProof.outcomeUnknown && !activityOutcomeUnknown)
        val fence = OwnedDailyUseCoreFence(knownCatalog.stateVersion)
        for (id in ownedProfiles.asReversed()) {
            requireQuietOriginals(); val before = catalog(); fence.requireAcknowledgedSnapshot(before.stateVersion)
            val summary = profiles.beforeDelete(id, before.activeProfileId, before.profilesList)
            val request = ExecuteRequest.newBuilder().setDeleteProfile(DeleteProfileRequest.newBuilder().setProfileId(id)
                .setOwner(ProfileCatalogMutationOwner.newBuilder().setCatalogStateVersion(before.stateVersion)
                    .setCatalogActiveProfileId(before.activeProfileId).setSummary(summary))).build()
            val envelope = core.mutationEnvelope(request, Operation.OPERATION_DELETE_PROFILE)
            putProto("delete-$id-original-request.pb", envelope, "actual-test-client-before-send-RequestEnvelope")
            fence.beginMutation(envelope.mutationRef)
            val deleted = core.execute(envelope).deleteProfile
            check(deleted.profileId == id); fence.committed(deleted.mutation)
            val after = catalog(); fence.requireAcknowledgedSnapshot(after.stateVersion)
            profiles.deleted(id, after.activeProfileId, after.profilesList); knownCatalog = after
            putProto("delete-$id-actual-response.pb", deleted, "actual-production-typed-response")
        }
    }
}
