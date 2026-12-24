package app.netpilot.android

import android.database.sqlite.SQLiteDatabase
import android.os.SystemClock
import android.os.Build
import android.system.ErrnoException
import android.system.StructStat
import android.util.JsonReader
import android.util.JsonToken
import android.system.Os
import android.system.OsConstants
import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
import app.netpilot.contract.v1.ExecuteRequest
import app.netpilot.contract.v1.GetProfileLifecycleRequest
import app.netpilot.contract.v1.GetProfileRevisionRequest
import app.netpilot.contract.v1.ListProfilesRequest
import app.netpilot.contract.v1.ProfileContentDescriptor
import app.netpilot.contract.v1.ReadRuleDraftRequest
import app.netpilot.contract.v1.ReadRuleDraftResponse
import java.io.ByteArrayOutputStream
import java.io.File
import java.io.ByteArrayInputStream
import java.io.FileInputStream
import java.io.InputStreamReader
import java.security.MessageDigest
import org.json.JSONObject
import org.json.JSONArray
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Assume.assumeTrue
import org.junit.Test
import org.junit.runner.RunWith

/** Run only after a no-clear install -r; the paired script owns before/after comparison. */
@RunWith(AndroidJUnit4::class)
class AndroidUpgradeRetentionInstrumentedTest {
    private companion object {
        const val EXPECTED_CORE_STORAGE_SCHEMA = 33
        const val EXPECTED_PHYSICAL_SCHEMA = 10
        const val MAX_PROFILE_BYTES = 1024 * 1024
        const val MAX_BACKUP_BYTES = 4 * 1024 * 1024
        const val MAX_HISTORY_BYTES = 32L * 1024 * 1024
        const val CHUNK_BYTES = 48 * 1024
    }

    @Test fun existingProfileDatabaseInitializesWithoutReplacingItsAuthority() {
        rejectNoGcReferenceArguments()
        assumeTrue(
            "retained upgrade requires the captured before/after installation journey",
            InstrumentationRegistry.getArguments().getString("netpilotRetainedUpgrade") == "true",
        )
        val context = InstrumentationRegistry.getInstrumentation().targetContext
        val file = File(context.noBackupFilesDir, "netpilot/netpilot-runtime-history.sqlite3")
        assertTrue("retained upgrade needs an existing Core database", file.isFile)
        val hostFile = AndroidSqlitePlatformStateStore.databaseFile(context)
        assertTrue("retained upgrade needs its existing Host database", hostFile.isFile)
        val before = readHostAdoption(hostFile)
        assertEquals("retained upgrade must preserve the completed handoff", "complete", before[1])
        AndroidNetpilotCoreRuntime.ensureInitialized(context)
        // Core alone can initialize even after Application.onCreate erased the Host witness.
        // Require the same production graph that Activity and Quick Settings must publish.
        val composition = AndroidNetpilotPlatformStateProcessRuntime.acquire(context)
        assertEquals(before[0], composition.repository.snapshotAuthority().hostStateVersion.lineage)
        assertEquals(before, readHostAdoption(hostFile))
        openRetainedDatabase(file).use { db ->
            db.rawQuery("PRAGMA quick_check", null).use {
                assertTrue(it.moveToFirst())
                assertEquals("ok", it.getString(0))
            }
            db.rawQuery("SELECT state_schema FROM core_state_meta WHERE singleton=1", null).use {
                assertTrue(it.moveToFirst())
                assertEquals(EXPECTED_CORE_STORAGE_SCHEMA, it.getInt(0))
            }
            db.rawQuery("SELECT length(payload) FROM core_business_state WHERE singleton=1", null).use {
                assertTrue(it.moveToFirst())
                assertTrue(it.getLong(0) > 0)
            }
        }
    }

    /** Run "before" on a populated v30–33 install, then "after" with the same nonce after install -r. */
    @Test fun populatedSchema30RetainsSelectorsRecoveryGrantsBlobsAndJournal() {
        rejectNoGcReferenceArguments()
        val args = InstrumentationRegistry.getArguments()
        val phase = args.getString("netpilotSpeedPriorUpgradePhase")
        assumeTrue("paired Core retention journey", phase == "before" || phase == "after")
        val sourceSchema = args.getString("netpilotSourceCoreSchema", "30").toInt()
        check(sourceSchema in 30..33)
        val run = args.getString("netpilotSpeedPriorUpgradeRun").orEmpty()
        check(Regex("[0-9a-f]{16}").matches(run))
        val context = InstrumentationRegistry.getInstrumentation().targetContext
        val root = File(context.noBackupFilesDir, "netpilot")
        val witness = File(context.filesDir, "speed-prior-upgrade-$run.sha256")
        val before = phase == "before"
        if (!before) AndroidNetpilotCoreRuntime.ensureInitialized(context)
        val fingerprint = openRetainedDatabase(File(root, "netpilot-runtime-history.sqlite3")).use { db ->
            val predecessor = when (sourceSchema) {
                30 -> 6
                33 -> 8
                else -> 7
            }
            assertEquals(if (before) predecessor else EXPECTED_PHYSICAL_SCHEMA, db.version)
            db.rawQuery("SELECT state_schema,storage_schema FROM core_state_meta", null).use { row ->
                check(row.moveToFirst())
                assertEquals(if (before) sourceSchema else EXPECTED_CORE_STORAGE_SCHEMA, row.getInt(0))
                assertEquals(1, row.getInt(1))
            }
            db.rawQuery("SELECT count(*) FROM sqlite_master WHERE type='table' AND name='core_speed_prior'", null).use { row ->
                check(row.moveToFirst())
                assertEquals(if (before && sourceSchema == 30) 0 else 1, row.getInt(0))
            }
            db.rawQuery("SELECT count(*) FROM sqlite_master WHERE type='table' AND name='core_target_evidence'", null).use { row ->
                check(row.moveToFirst())
                assertEquals(if (before && sourceSchema < 33) 0 else 1, row.getInt(0))
            }
            db.rawQuery("SELECT count(*) FROM sqlite_master WHERE type='table' AND name='core_interaction_prior'", null).use { row ->
                check(row.moveToFirst())
                assertEquals(if (before) 0 else 1, row.getInt(0))
            }
            db.rawQuery("SELECT count(*) FROM sqlite_master WHERE type='table' AND name='core_opening_prior'", null).use { row ->
                check(row.moveToFirst())
                assertEquals(if (before) 0 else 1, row.getInt(0))
            }
            populatedUpgradeFingerprint(root, db)
        }
        if (before) {
            check(witness.createNewFile())
            witness.writeText(fingerprint)
        } else {
            check(witness.isFile && witness.length() == 71L)
            assertEquals(witness.readText(), fingerprint)
        }
    }

    private fun populatedUpgradeFingerprint(root: File, db: SQLiteDatabase): String {
        val digest = MessageDigest.getInstance("SHA-256")
        db.rawQuery(
            "SELECT m.database_id,m.lineage,m.generation,m.mutation_journal_generation,m.mutation_dedupe_floor_unix_ms," +
                "r.lineage,r.generation,r.mutation_journal_generation,r.mutation_dedupe_floor_unix_ms,h.storage_schema " +
                "FROM core_state_meta m JOIN core_state_recovery r USING(singleton) JOIN runtime_history_meta h USING(singleton)",
            null,
        ).use { row ->
            check(row.moveToFirst() && row.getInt(9) == 1)
            for (i in 0..9) frame(digest, row.getString(i))
            check(!row.moveToNext())
        }
        val descriptors = mutableSetOf<Pair<String, Long>>()
        for ((name, table, column) in listOf(Triple("current", "core_business_state", "payload"), Triple("recovery", "core_state_recovery", "business_payload"))) {
            val bytes = upgradeBlob(db, column, "$table WHERE singleton=1", null)
            try {
                val state = JSONObject(String(bytes, Charsets.UTF_8))
                val profiles = state.getJSONObject("profiles")
                check(profiles.keys().asSequence().any {
                    (profiles.getJSONObject(it).optJSONObject("selector_overrides")?.optJSONObject("selections")?.length() ?: 0) > 0
                })
                val grants = state.getJSONObject("enhancement_grants").getJSONArray("slots")
                check((0 until grants.length()).any { grants.getJSONObject(it).optJSONObject("record") != null })
                val logical = UpgradeProjectionDigest.sha256(bytes, state) { key ->
                    upgradeBlob(db, "payload", "core_target_evidence WHERE digest=?", arrayOf(key))
                }
                frame(digest, name, logical)
                referenceBusinessRoots(bytes, name) {}.values.forEach { descriptors.addAll(it) }
            } finally { bytes.fill(0) }
        }
        check(descriptors.isNotEmpty())
        for ((hash, length) in descriptors.sortedBy { it.first }) {
            val file = File(File(root, "profile-content/blobs"), hash.removePrefix("sha256:") + ".blob")
            check(file.absoluteFile == file.canonicalFile && file.isFile && file.length() == length)
            val bytes = file.readBytes()
            try {
                check(sha256(bytes) == hash)
                frame(digest, hash, length.toString())
            } finally { bytes.fill(0) }
        }
        db.rawQuery("SELECT logical_id,fingerprint,payload_sha256,state,terminal_lineage,terminal_generation,result_sha256 FROM core_mutation_journal ORDER BY logical_id", null).use { rows ->
            check(rows.moveToFirst())
            do {
                for (i in 0..6) frame(digest, rows.getString(i))
            } while (rows.moveToNext())
        }
        return hexDigest(digest)
    }

    // A populated pre-33 cache can exceed Android's CursorWindow size.
    private fun upgradeBlob(db: SQLiteDatabase, column: String, source: String, args: Array<String>?): ByteArray {
        val size = db.rawQuery("SELECT length($column) FROM $source", args).use {
            check(it.moveToFirst())
            it.getLong(0).also { n -> check(n in 1L..(64L * 1024 * 1024 + 65536)) }.toInt()
        }
        val result = ByteArray(size)
        var offset = 0
        while (offset < size) {
            val length = minOf(CHUNK_BYTES, size - offset)
            db.rawQuery("SELECT substr($column,${offset + 1},$length) FROM $source", args).use {
                check(it.moveToFirst())
                val part = it.getBlob(0)
                try {
                    check(part.size == length)
                    part.copyInto(result, offset)
                } finally { part.fill(0) }
            }
            offset += length
        }
        return result
    }

    /** Reads retained bodies in the app process; no response protobuf or original identity leaves it. */
    @Test fun existingContentBodiesAreReadableWithoutMutation() {
        rejectNoGcReferenceArguments()
        val arguments = InstrumentationRegistry.getArguments()
        assumeTrue(
            "explicit retained-content read only",
            arguments.getString("netpilotReadonlyRetainedContent") == "true",
        )
        val run = arguments.getString("netpilotReadonlyRetainedContentRun").orEmpty()
        check(Regex("[0-9a-f]{16}").matches(run)) { "a fresh retained-content run is required" }
        val context = InstrumentationRegistry.getInstrumentation().targetContext
        val parent = File(context.filesDir.canonicalFile, "retentionlab")
        if (!parent.exists()) Os.mkdir(parent.absolutePath, 0b111000000)
        check(parent.canonicalFile == parent.absoluteFile && parent.isDirectory)
        val parentStat = Os.lstat(parent.absolutePath)
        check(OsConstants.S_ISDIR(parentStat.st_mode) && parentStat.st_uid == Os.getuid() && (parentStat.st_mode and 0b111111) == 0)
        val directory = File(parent, run)
        // mkdir, not mkdirs: an existing nonce is never read, overwritten or deleted.
        Os.mkdir(directory.absolutePath, 0b111000000)
        val summary = JSONObject().put("schema_version", 1).put("passed", false)
            .put("run_sha256", sha256(run.toByteArray(Charsets.UTF_8)))
            .put("known_stage_lease_count", 0).put("stage_lease_readability_known", false)
            .put("normal_core_initialization_attempted", false).put("normal_core_initialization_completed", false)
            .put("startup_may_write_or_run_existing_gc", true).put("read_only_phase_started", false)
            .put("whole_P02", false)
        val deadline = SystemClock.elapsedRealtime() + 90_000
        var step = 0
        var failed = false
        try {
            // Bootstrap is the normal production startup, including its existing migration/GC.
            // It is separate from the read-only business phase and is never close/reopen.
            summary.put("normal_core_initialization_attempted", true)
            AndroidNetpilotCoreRuntime.ensureInitialized(context)
            summary.put("normal_core_initialization_completed", true)
            // Each read uses the already initialized owner; no RPC re-initializes Core.
            val core = CoreControlV1ConnectedTestClient(context, ensureCoreInitialized = {})
            val daily = AndroidDailyUseProcessRuntime.acquire(context)
            summary.put("read_only_phase_started", true)
            fun inTime() { check(SystemClock.elapsedRealtime() < deadline) }
            step = 1
            val before = core.listProfiles(ListProfilesRequest.newBuilder().setPageSize(256).build())
            check(before.nextPageToken.isEmpty() && before.profilesCount in 1..256)
            check(before.profilesList.map { it.id }.distinct().size == before.profilesCount)
            val currentDigest = MessageDigest.getInstance("SHA-256")
            val historyDigest = MessageDigest.getInstance("SHA-256")
            var currentBytes = 0L
            var historyBytes = 0L
            var historyCount = 0
            var historyChunks = 0
            for (profile in before.profilesList.sortedBy { it.id }) {
                inTime()
                step = 2
                val value = core.getProfileContent(profile.id, profile.contentSha256)
                val bytes = value.content.toByteArray(Charsets.UTF_8)
                try {
                    check(value.profileId == profile.id && bytes.size in 1..MAX_PROFILE_BYTES)
                    check(value.contentSizeBytes == bytes.size.toLong() && profile.contentSizeBytes == value.contentSizeBytes)
                    check(sha256(bytes) == profile.contentSha256 && value.contentSha256 == profile.contentSha256)
                    frame(currentDigest, profile.id, value.contentSha256, bytes.size.toString())
                    currentBytes += bytes.size
                } finally { bytes.fill(0) }
                step = 3
                val lifecycleRequest = ExecuteRequest.newBuilder().setGetProfileLifecycle(
                    GetProfileLifecycleRequest.newBuilder().setProfileId(profile.id),
                ).build()
                val lifecycle = core.execute(core.readEnvelope(lifecycleRequest)).getProfileLifecycle
                check(lifecycle.profileId == profile.id && lifecycle.configurationRevision.isNotEmpty())
                check(lifecycle.revisionsCount <= 5 && lifecycle.revisionsList.map { it.revisionId }.distinct().size == lifecycle.revisionsCount)
                for (revision in lifecycle.revisionsList.sortedBy { it.revisionId }) {
                    check(Regex("sha256:[0-9a-f]{64}").matches(revision.revisionId))
                    var descriptor: ProfileContentDescriptor? = null
                    val bodyDigest = MessageDigest.getInstance("SHA-256")
                    var offset = 0L
                    var complete = false
                    // <=4 MiB at <=48 KiB per response: 86 original chunks at most.
                    repeat((MAX_BACKUP_BYTES + CHUNK_BYTES - 1) / CHUNK_BYTES) {
                        if (complete) return@repeat
                        inTime()
                        step = 4
                        val request = ExecuteRequest.newBuilder().setGetProfileRevision(
                            GetProfileRevisionRequest.newBuilder().setProfileId(profile.id)
                                .setRevisionId(revision.revisionId)
                                .setExpectedConfigurationRevision(lifecycle.configurationRevision)
                                .setOffsetBytes(offset).setMaxChunkBytes(CHUNK_BYTES),
                        ).build()
                        val response = core.execute(core.readEnvelope(request)).getProfileRevision
                        check(response.hasBackupDescriptor())
                        val expected = descriptor ?: response.backupDescriptor.also { descriptor = it }
                        check(expected.hasContentSizeBytes() && expected.hasContentSha256())
                        check(expected.contentSizeBytes in 1..MAX_BACKUP_BYTES.toLong())
                        check(expected.contentSha256 == revision.revisionId && response.backupDescriptor == expected)
                        check(response.offsetBytes == offset && response.chunk.size() in 1..CHUNK_BYTES)
                        check(offset + response.chunk.size() <= expected.contentSizeBytes)
                        val chunk = response.chunk.toByteArray()
                        try { bodyDigest.update(chunk) } finally { chunk.fill(0) }
                        offset += response.chunk.size()
                        historyChunks++
                        check(response.complete == (offset == expected.contentSizeBytes))
                        complete = response.complete
                    }
                    check(complete && descriptor != null && hexDigest(bodyDigest) == revision.revisionId)
                    historyBytes += offset
                    check(historyBytes <= MAX_HISTORY_BYTES)
                    historyCount++
                    frame(historyDigest, profile.id, revision.revisionId, offset.toString())
                }
                // A concurrent configuration/history change is a failed read fence, never success.
                inTime()
                check(core.execute(core.readEnvelope(lifecycleRequest)).getProfileLifecycle == lifecycle)
            }
            summary.put("current_profile_count", before.profilesCount).put("current_body_bytes", currentBytes)
                .put("current_body_digest_sha256", hexDigest(currentDigest))
                .put("history_revision_count", historyCount).put("history_present", historyCount > 0).put("history_body_bytes", historyBytes)
                .put("history_chunk_count", historyChunks).put("history_body_digest_sha256", hexDigest(historyDigest))
                .put("current_and_history_readable", true)
            step = 5
            val draftFile = File(context.noBackupFilesDir.canonicalFile, "netpilot-rule-drafts/documents.pb")
            val draftBefore = draftBytes(draftFile)
            try {
                val snapshot = draftBefore?.let { ReadRuleDraftResponse.parseFrom(it) } ?: ReadRuleDraftResponse.getDefaultInstance()
                check(snapshot.documentsCount <= AndroidRuleDraftStore.MAX_DOCUMENTS)
                val draftDigest = MessageDigest.getInstance("SHA-256")
                var draftCount = 0
                var draftJsonBytes = 0L
                // Include retained drafts whose profile is no longer in the catalog. Identities stay in RAM.
                val owners = snapshot.documentsList.map { it.profileId }.distinct().sorted()
                for (owner in owners.ifEmpty { listOf("retention-read-$run") }) {
                    inTime()
                    val actual = daily.execute(ExecuteRequest.newBuilder().setReadRuleDraft(
                        ReadRuleDraftRequest.newBuilder().setProfileId(owner),
                    ).build()).readRuleDraft
                    val expected = snapshot.documentsList.filter { it.profileId == owner }
                    check(actual.documentsList.toSet() == expected.toSet() && actual.documentsCount == expected.size)
                    for (document in actual.documentsList.sortedBy { it.ruleId }) {
                        val bytes = document.json.toByteArray()
                        try {
                            check(bytes.size in 1..AndroidRuleDraftStore.MAX_DOCUMENT_BYTES)
                            frame(draftDigest, document.profileId, document.ruleId, document.writeId, sha256(bytes))
                            draftJsonBytes += bytes.size
                            draftCount++
                        } finally { bytes.fill(0) }
                    }
                }
                check(draftCount == snapshot.documentsCount)
                val draftAfter = draftBytes(draftFile)
                try { check(if (draftBefore == null) draftAfter == null else draftAfter != null && draftBefore.contentEquals(draftAfter)) }
                finally { draftAfter?.fill(0) }
                summary.put("draft_snapshot_present", draftBefore != null)
                    .put("draft_snapshot_sha256", sha256(draftBefore ?: byteArrayOf()))
                    .put("draft_document_count", draftCount).put("drafts_present", draftCount > 0).put("draft_json_bytes", draftJsonBytes)
                    .put("draft_body_digest_sha256", hexDigest(draftDigest)).put("drafts_readable", true)
            } finally { draftBefore?.fill(0) }
            step = 6
            inTime()
            check(core.listProfiles(ListProfilesRequest.newBuilder().setPageSize(256).build()) == before)
            summary.put("catalog_unchanged", true).put("passed", true)
        } catch (_: Throwable) {
            // Never attach a Core error, protobuf, JSON, subscription URL, path, ID or body to JUnit.
            failed = true
            summary.put("failure_step", step)
        } finally {
            val raw = summary.toString().toByteArray(Charsets.UTF_8)
            try {
                check(raw.size <= 16 * 1024)
                val fd = Os.open(File(directory, "summary.json").absolutePath,
                    OsConstants.O_WRONLY or OsConstants.O_CREAT or OsConstants.O_EXCL or OsConstants.O_NOFOLLOW, 0b110000000)
                try {
                    var offset = 0
                    while (offset < raw.size) {
                        val written = Os.write(fd, raw, offset, raw.size - offset)
                        check(written > 0)
                        offset += written
                    }
                    Os.fsync(fd)
                } finally { Os.close(fd) }
            } finally { raw.fill(0) }
        }
        check(!failed) { "retained content read failed; only the own summary failure_step is available" }
    }

    /** Metadata projection only: never initializes Core, opens a Host client, or reads blob bodies. */
    @Test fun retainedReferenceMetadataWithoutCoreInitialization() {
        val arguments = InstrumentationRegistry.getArguments()
        assumeTrue("explicit no-Go-GC reference metadata only", arguments.getString("netpilotNoGcReferenceMetadata") == "true")
        check(listOf("netpilotRetainedUpgrade", "netpilotReadonlyRetainedContent", "netpilotReadonlyRetainedContentRun")
            .none { arguments.containsKey(it) }) { "reference metadata and initializing journeys are mutually exclusive" }
        val run = arguments.getString("netpilotNoGcReferenceRun").orEmpty()
        check(Regex("[0-9a-f]{16}").matches(run)) { "a fresh reference metadata run is required" }
        val context = InstrumentationRegistry.getInstrumentation().targetContext
        val descriptor = try { referenceSummaryDescriptor(context.filesDir.canonicalFile, run) }
        catch (_: Throwable) { throw IllegalStateException("reference output unavailable; prior runs were kept") }
        val summary = JSONObject().put("schema_version", 1).put("kind", "retained_reference_metadata")
            .put("run_sha256", sha256(run.toByteArray(Charsets.UTF_8))).put("known", false)
            .put("sql_projection_known", false).put("stage_pin_projection_known", false)
            .put("collector_invoked_core", false).put("collector_invoked_gc", false)
            .put("body_readability_known", false).put("full_gc_graph_known", false)
            .put("whole_P02", false).put("no_deletion_permission", true)
            .put("application_bootstrap_may_write_marker", true)
            .put("sqlite_wal_shm_lock_metadata_may_change", true)
            .put("sqlite_atomic_nofollow_open_known", false)
            .put("system_wide_core_concurrency_known", false).put("reference_absence_proven", false)
            .put("concurrency_fence_scope", "self_library_maps_sql_data_version_and_database_metadata_double_read")
        var step = 0
        try {
            check(Build.VERSION.SDK_INT >= 27)
            val deadline = SystemClock.elapsedRealtime() + 15_000
            fun inTime() { check(SystemClock.elapsedRealtime() < deadline) }
            step = 1
            val mapsBefore = referenceProcessMaps()
            summary.put("self_go_library_mapped_before", mapsBefore.second)
                .put("self_maps_before_sha256", mapsBefore.first)
            // A mapped library is not proof that Core initialized; it prevents a no-Core conclusion.
            check(!mapsBefore.second)
            // Derive the existing input path without a Context getter that may create no_backup.
            val dataDirectory = File(context.applicationInfo.dataDir).canonicalFile
            val dataDirectoryBefore = referencePrivateDirectory(dataDirectory)
            val noBackup = File(dataDirectory, "no_backup")
            val noBackupBefore = referencePrivateDirectory(noBackup, frameworkManaged = true)
            val root = File(noBackup, "netpilot")
            referencePrivateDirectory(root)
            val database = File(root, "netpilot-runtime-history.sqlite3")
            val dbBefore = referenceDatabaseFiles(database)
            step = 2
            openRetainedDatabase(database).use { db ->
                val dataVersion = referenceDataVersion(db)
                val first = referenceSqlProjection(db, ::inTime)
                step = 3
                val second = referenceSqlProjection(db, ::inTime)
                check(first == second)
                check(dataVersion == referenceDataVersion(db))
                check(dbBefore == referenceDatabaseFiles(database))
                inTime()
                step = 4
                val mapsAfter = referenceProcessMaps()
                summary.put("self_go_library_mapped_after", mapsAfter.second)
                    .put("self_maps_after_sha256", mapsAfter.first)
                check(!mapsAfter.second)
                val categories = first.roots
                val counts = JSONObject()
                val roots = sortedMapOf<String, JSONObject>()
                for ((category, descriptors) in categories) {
                    counts.put(category, descriptors.size)
                    for ((hash, size) in descriptors) {
                        val value = roots.getOrPut(hash) {
                            JSONObject().put("content_sha256", hash).put("content_size_bytes", size).put("category_counts", JSONObject())
                        }
                        check(value.getLong("content_size_bytes") == size)
                        val occurrences = value.getJSONObject("category_counts")
                        occurrences.put(category, occurrences.optInt(category) + 1)
                    }
                }
                val output = JSONArray()
                for (value in roots.values) output.put(value)
                summary.put("reference_categories", counts).put("reference_hash_count", roots.size)
                    .put("reference_hashes", output).put("sql_projection_sha256", first.fingerprint)
                    .put("recovery_row_count", first.recoveryCount)
                    .put("sql_projection_known", true)
                // These are projections observed stable across two reads, never the complete GC root set.
                // In-memory save baselines, active mutation ownership and other processes remain unknown.
            }
            // Closing SQLite can change WAL/SHM state too; do not publish known before this fence.
            check(dbBefore == referenceDatabaseFiles(database))
            check(dataDirectoryBefore == referencePrivateDirectory(dataDirectory))
            check(noBackupBefore == referencePrivateDirectory(noBackup, frameworkManaged = true))
            inTime()
            val finalMaps = referenceProcessMaps()
            summary.put("self_go_library_mapped_at_finish", finalMaps.second)
            check(!finalMaps.second)
            summary.put("known", true).put("status", "known_sql_projection_full_gc_graph_unknown")
        } catch (_: Throwable) {
            // Fixed code only. Do not export a path, identity, subscription, JSON, body or exception.
            summary.put("failure_step", step).put("status", "unknown").put("known", false)
                .put("sql_projection_known", false).put("stage_pin_projection_known", false)
            listOf("reference_categories", "reference_hash_count", "reference_hashes", "sql_projection_sha256",
                "recovery_row_count").forEach { summary.remove(it) }
        } finally {
            val raw = summary.toString().toByteArray(Charsets.UTF_8)
            try {
                check(raw.size <= 1024 * 1024)
                var offset = 0
                while (offset < raw.size) {
                    val written = Os.write(descriptor, raw, offset, raw.size - offset)
                    check(written > 0)
                    offset += written
                }
                Os.fsync(descriptor)
            } catch (_: Throwable) {
                throw IllegalStateException("reference summary could not be completed; existing input files were kept")
            } finally {
                raw.fill(0)
                try { Os.close(descriptor) }
                catch (_: Throwable) { throw IllegalStateException("reference summary close was not confirmed") }
            }
        }
        check(summary.getBoolean("known")) { "reference metadata is unknown; only the own bounded summary is available" }
    }

    private fun rejectNoGcReferenceArguments() {
        val arguments = InstrumentationRegistry.getArguments()
        check(!arguments.containsKey("netpilotNoGcReferenceMetadata") && !arguments.containsKey("netpilotNoGcReferenceRun")) {
            "reference metadata and initializing journeys are mutually exclusive"
        }
    }

    private fun referenceSummaryDescriptor(files: File, run: String): java.io.FileDescriptor {
        // Android manages files as 0771 on this device; its enclosing app root remains private.
        referencePrivateDirectory(files.parentFile!!)
        referencePrivateDirectory(files, frameworkManaged = true)
        val parent = File(files, "referenceprobe")
        try { Os.mkdir(parent.absolutePath, 0b111000000) }
        catch (failure: ErrnoException) { if (failure.errno != OsConstants.EEXIST) throw failure }
        referencePrivateDirectory(parent)
        val directory = File(parent, run)
        Os.mkdir(directory.absolutePath, 0b111000000) // EXCL: never reuse, replace, or clean a prior run.
        referencePrivateDirectory(directory)
        val descriptor = Os.open(File(directory, "summary.json").absolutePath,
            OsConstants.O_WRONLY or OsConstants.O_CREAT or OsConstants.O_EXCL or OsConstants.O_CLOEXEC or OsConstants.O_NOFOLLOW,
            0b110000000)
        try {
            val stat = Os.fstat(descriptor)
            check(OsConstants.S_ISREG(stat.st_mode) && stat.st_uid == Os.getuid() && (stat.st_mode and 0b111111111) == 0b110000000)
            return descriptor
        } catch (failure: Throwable) { Os.close(descriptor); throw failure }
    }

    private data class ReferenceProjection(
        val fingerprint: String,
        val roots: Map<String, List<Pair<String, Long>>>,
        val recoveryCount: Int = 0,
    )

    private fun referencePrivateDirectory(file: File, frameworkManaged: Boolean = false): String {
        check(file.absoluteFile == file.canonicalFile)
        val before = Os.lstat(file.absolutePath)
        val privateMode = (before.st_mode and 0b111111) == 0
        val managedFilesMode = frameworkManaged && (before.st_mode and 0b111111111) in setOf(0b111111000, 0b111111001)
        check(OsConstants.S_ISDIR(before.st_mode) && before.st_uid == Os.getuid() && (privateMode || managedFilesMode))
        val descriptor = Os.open(file.absolutePath, OsConstants.O_RDONLY or OsConstants.O_NONBLOCK or OsConstants.O_NOFOLLOW or OsConstants.O_CLOEXEC, 0)
        try {
            val opened = Os.fstat(descriptor)
            check(OsConstants.S_ISDIR(opened.st_mode) && referenceStat(before) == referenceStat(opened))
        }
        finally { Os.close(descriptor) }
        check(referenceStat(before) == referenceStat(Os.lstat(file.absolutePath)))
        return referenceStat(before)
    }

    private fun referenceStat(value: StructStat): String {
        check(Build.VERSION.SDK_INT >= 27)
        return listOf(value.st_dev, value.st_ino, value.st_mode.toLong(), value.st_uid.toLong(), value.st_gid.toLong(), value.st_nlink, value.st_size,
            value.st_mtim.tv_sec, value.st_mtim.tv_nsec, value.st_ctim.tv_sec, value.st_ctim.tv_nsec).joinToString(":")
    }

    private fun referenceRegularStat(file: File, maximum: Long): String {
        check(file.absoluteFile == file.canonicalFile)
        val value = Os.lstat(file.absolutePath)
        check(OsConstants.S_ISREG(value.st_mode) && value.st_nlink == 1L && value.st_uid == Os.getuid() && (value.st_mode and 0b111111) == 0)
        check(value.st_size in 0..maximum)
        return referenceStat(value)
    }

    private fun referenceProcessMaps(): Pair<String, Boolean> {
        val bytes = FileInputStream("/proc/self/maps").use { input ->
            val result = ByteArrayOutputStream()
            val buffer = ByteArray(8192)
            try {
                while (true) {
                    val count = input.read(buffer)
                    if (count < 0) break
                    check(result.size() + count <= 2 * 1024 * 1024)
                    result.write(buffer, 0, count)
                }
                result.toByteArray()
            } finally { buffer.fill(0) }
        }
        try {
            check(bytes.isNotEmpty())
            return sha256(bytes) to bytes.toString(Charsets.UTF_8).lineSequence().any { it.contains("libgojni.so") }
        } finally { bytes.fill(0) }
    }

    private fun referenceDatabaseFiles(database: File): String {
        val parent = referencePrivateDirectory(database.parentFile!!)
        val digest = MessageDigest.getInstance("SHA-256")
        frame(digest, parent)
        // The Android SQLite API reopens its path: this is checked private-path NOFOLLOW fencing,
        // not an atomic SQLite NOFOLLOW guarantee. WAL/SHM can receive SQLite lock metadata writes.
        for (suffix in listOf("", "-wal", "-shm", "-journal")) {
            val file = File(database.absolutePath + suffix)
            try {
                val before = referenceRegularStat(file, 64L * 1024 * 1024)
                val descriptor = Os.open(file.absolutePath, OsConstants.O_RDONLY or OsConstants.O_NOFOLLOW or OsConstants.O_NONBLOCK or OsConstants.O_CLOEXEC, 0)
                try { check(before == referenceStat(Os.fstat(descriptor))) }
                finally { Os.close(descriptor) }
                check(before == referenceRegularStat(file, 64L * 1024 * 1024))
                frame(digest, suffix, before)
            } catch (failure: ErrnoException) {
                check(suffix.isNotEmpty() && failure.errno == OsConstants.ENOENT)
                frame(digest, suffix, "absent")
            }
        }
        return hexDigest(digest)
    }

    private fun referenceDataVersion(db: SQLiteDatabase): Long {
        db.rawQuery("PRAGMA user_version", null).use { row ->
            check(row.moveToFirst() && row.getInt(0) == EXPECTED_PHYSICAL_SCHEMA && !row.moveToNext())
        }
        return db.rawQuery("PRAGMA data_version", null).use { row ->
            check(row.moveToFirst())
            val version = row.getLong(0)
            check(version > 0 && !row.moveToNext())
            version
        }
    }

    private fun referenceSqlProjection(db: SQLiteDatabase, inTime: () -> Unit): ReferenceProjection {
        inTime()
        // One row/statement snapshot; SQL CASE bounds CursorWindow allocation before either BLOB crosses JNI.
        val sql = "SELECT m.state_schema,m.storage_schema,m.database_id,m.lineage,m.generation," +
            "m.mutation_journal_generation,m.mutation_dedupe_floor_unix_ms,length(c.payload)," +
            "CASE WHEN typeof(c.payload)='blob' AND (r.singleton IS NULL OR typeof(r.business_payload)='blob') " +
            "AND length(c.payload)+coalesce(length(r.business_payload),0)<=1048576 THEN c.payload END," +
            "r.lineage,r.generation,r.mutation_journal_generation,r.mutation_dedupe_floor_unix_ms,length(r.business_payload)," +
            "CASE WHEN typeof(c.payload)='blob' AND typeof(r.business_payload)='blob' " +
            "AND length(c.payload)+coalesce(length(r.business_payload),0)<=1048576 THEN r.business_payload END " +
            "FROM core_state_meta m JOIN core_business_state c ON c.singleton=m.singleton " +
            "LEFT JOIN core_state_recovery r ON r.singleton=m.singleton WHERE m.singleton=1"
        return db.rawQuery(sql, null).use { row ->
            check(row.moveToFirst() && row.getInt(0) == EXPECTED_CORE_STORAGE_SCHEMA && row.getInt(1) == 1)
            check(Regex("runtime_history_[0-9a-f]{32}").matches(row.getString(2)))
            check(row.getString(2).removePrefix("runtime_history_").any { it != '0' })
            check(Regex("s1:[0-9a-f]{32}").matches(row.getString(3)))
            check(row.getLong(4) > 0 && row.getLong(5) > 0 && row.getLong(6) >= 0)
            check(row.getLong(7) in 1L..1048576L && !row.isNull(8))
            val digest = MessageDigest.getInstance("SHA-256")
            for (index in 0..7) frame(digest, row.getString(index)) // Raw authority stays in RAM; output only SHA.
            val roots = linkedMapOf<String, List<Pair<String, Long>>>()
            val current = row.getBlob(8)
            try {
                check(current.size.toLong() == row.getLong(7))
                frame(digest, sha256(current))
                roots.putAll(referenceBusinessRoots(current, "current", inTime))
            } finally { current.fill(0) }
            val recoveryCount = if (row.isNull(9)) {
                check((10..14).all { row.isNull(it) })
                0
            } else {
                check(row.getString(9) == row.getString(3) && row.getLong(10) in 1L until row.getLong(4))
                check(row.getLong(11) > 0 && row.getLong(12) >= 0 && row.getLong(13) in 1L..1048576L && !row.isNull(14))
                for (index in 9..13) frame(digest, row.getString(index))
                val recovery = row.getBlob(14)
                try {
                    check(recovery.size.toLong() == row.getLong(13))
                    frame(digest, sha256(recovery))
                    roots.putAll(referenceBusinessRoots(recovery, "recovery", inTime))
                } finally { recovery.fill(0) }
                1
            }
            if (recoveryCount == 0) {
                roots["recovery_current"] = emptyList()
                roots["recovery_history"] = emptyList()
            }
            check(!row.moveToNext())
            inTime()
            ReferenceProjection(hexDigest(digest), roots, recoveryCount)
        }
    }

    private fun referenceBusinessRoots(raw: ByteArray, prefix: String, inTime: () -> Unit): Map<String, List<Pair<String, Long>>> {
        val current = mutableListOf<Pair<String, Long>>()
        val history = mutableListOf<Pair<String, Long>>()
        JsonReader(InputStreamReader(ByteArrayInputStream(raw), Charsets.UTF_8)).use { reader ->
            reader.isLenient = false
            val fields = mutableSetOf<String>()
            reader.beginObject()
            while (reader.hasNext()) {
                val field = reader.nextName()
                check(fields.add(field))
                if (field != "profiles") { reader.skipValue(); continue }
                val profiles = mutableSetOf<String>()
                reader.beginObject()
                while (reader.hasNext()) {
                    inTime()
                    check(profiles.add(reader.nextName()) && profiles.size <= 256)
                    var content: Pair<String, Long>? = null
                    val profileFields = mutableSetOf<String>()
                    reader.beginObject()
                    while (reader.hasNext()) {
                        val profileField = reader.nextName()
                        check(profileFields.add(profileField))
                        when (profileField) {
                            "content_ref" -> content = referenceDescriptor(reader, MAX_PROFILE_BYTES.toLong())
                            "history" -> {
                                reader.beginArray()
                                var revisions = 0
                                while (reader.hasNext()) {
                                    check(++revisions <= 5)
                                    var backup: Pair<String, Long>? = null
                                    val revisionFields = mutableSetOf<String>()
                                    reader.beginObject()
                                    while (reader.hasNext()) {
                                        val revisionField = reader.nextName()
                                        check(revisionFields.add(revisionField))
                                        if (revisionField == "backup_ref") backup = referenceDescriptor(reader, MAX_BACKUP_BYTES.toLong())
                                        else reader.skipValue()
                                    }
                                    reader.endObject()
                                    history.add(checkNotNull(backup))
                                }
                                reader.endArray()
                            }
                            else -> reader.skipValue()
                        }
                    }
                    reader.endObject()
                    current.add(checkNotNull(content))
                }
                reader.endObject()
            }
            reader.endObject()
            check(reader.peek() == JsonToken.END_DOCUMENT)
        }
        return linkedMapOf("${prefix}_current" to current.sortedBy { it.first }, "${prefix}_history" to history.sortedBy { it.first })
    }

    private fun referenceDescriptor(reader: JsonReader, maximum: Long): Pair<String, Long> {
        var hash: String? = null
        var size: Long? = null
        val fields = mutableSetOf<String>()
        reader.beginObject()
        while (reader.hasNext()) {
            when (reader.nextName().also { check(fields.add(it)) }) {
                "content_sha256" -> { check(reader.peek() == JsonToken.STRING); hash = reader.nextString().also { check(Regex("sha256:[0-9a-f]{64}").matches(it)) } }
                "content_size_bytes" -> size = referenceJsonLong(reader).also { check(it in 1..maximum) }
                else -> error("unsupported reference descriptor")
            }
        }
        reader.endObject()
        return checkNotNull(hash) to checkNotNull(size)
    }

    private fun referenceJsonLong(reader: JsonReader): Long {
        check(reader.peek() == JsonToken.NUMBER)
        val raw = reader.nextString()
        check(Regex("0|[1-9][0-9]{0,18}").matches(raw))
        return raw.toLong()
    }

    private fun draftBytes(file: File): ByteArray? {
        if (!file.exists()) return null
        check(file.canonicalFile == file.absoluteFile && file.isFile)
        check(file.length() in 0..AndroidRuleDraftStore.MAX_SNAPSHOT_BYTES.toLong())
        return file.inputStream().use { input ->
            val output = ByteArrayOutputStream()
            val buffer = ByteArray(8192)
            try {
                while (true) {
                    val count = input.read(buffer)
                    if (count < 0) break
                    check(output.size() + count <= AndroidRuleDraftStore.MAX_SNAPSHOT_BYTES)
                    output.write(buffer, 0, count)
                }
                output.toByteArray()
            } finally { buffer.fill(0) }
        }
    }

    private fun frame(digest: MessageDigest, vararg values: String) {
        for (value in values) {
            val bytes = value.toByteArray(Charsets.UTF_8)
            try {
                digest.update(bytes.size.toString().toByteArray(Charsets.UTF_8))
                digest.update(':'.code.toByte())
                digest.update(bytes)
            } finally { bytes.fill(0) }
        }
    }

    private fun sha256(bytes: ByteArray): String = hexDigest(MessageDigest.getInstance("SHA-256").apply { update(bytes) })
    private fun hexDigest(digest: MessageDigest): String = "sha256:" + digest.digest().joinToString("") { "%02x".format(it.toInt() and 255) }

    private fun openRetainedDatabase(file: File): SQLiteDatabase = SQLiteDatabase.openDatabase(
        file.absolutePath, null, SQLiteDatabase.OPEN_READONLY or SQLiteDatabase.NO_LOCALIZED_COLLATORS,
        { throw IllegalStateException("retained database corruption; existing files were kept") },
    ).also { check(it.isReadOnly) }

    private fun readHostAdoption(file: File): List<String> =
        openRetainedDatabase(file).use { db ->
            db.rawQuery(
                "SELECT m.host_lineage, h.state, h.core_mutation_logical_id, h.adoption_witness_sha256 " +
                    "FROM platform_meta m JOIN routing_policy_handoff h ON h.singleton=m.singleton " +
                    "WHERE m.singleton=1",
                null,
            ).use { row ->
                assertTrue("retained Host adoption row is missing", row.moveToFirst())
                (0..3).map { index ->
                    assertTrue("retained Host adoption field is missing", !row.isNull(index))
                    row.getString(index)
                }
            }
        }
}
