package app.netpilot.android

import android.content.Context
import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
import app.netpilot.contract.v1.ActivateProfileRequest
import app.netpilot.contract.v1.CoreLifecycleState
import app.netpilot.contract.v1.DeleteProfileRequest
import app.netpilot.contract.v1.ExecuteRequest
import app.netpilot.contract.v1.ExecuteResponse
import app.netpilot.contract.v1.ListMutationsRequest
import app.netpilot.contract.v1.MutationReceipt
import app.netpilot.contract.v1.MutationRef
import app.netpilot.contract.v1.MutationState
import app.netpilot.contract.v1.Operation
import app.netpilot.contract.v1.ProfileContentLease
import app.netpilot.contract.v1.QueryMutationRequest
import app.netpilot.contract.v1.QueryMutationResponse
import app.netpilot.contract.v1.RenameProfileRequest
import app.netpilot.contract.v1.SaveProfileRequest
import io.nekohasekai.netpilot.Netpilot
import android.database.sqlite.SQLiteDatabase
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith
import java.io.File
import java.util.UUID

/** Exercises the production no-backup Core journal through the Go Mobile control.v1 binary ABI. */
@RunWith(AndroidJUnit4::class)
class ControlV1MutationJournalInstrumentedTest {
    @Test
    fun productionNoBackupJournalSurvivesOwnerReloadAcrossAllProfileMutations() {
        val context = InstrumentationRegistry.getInstrumentation().targetContext.applicationContext
        val runID = UUID.randomUUID().toString().replace("-", "").lowercase()
        val sourceName = "instrumented-journal-$runID.yaml"
        val renamedSourceName = "instrumented-journal-$runID-renamed.yaml"
        val content = "# $runID\nproxies: []\nproxy-groups: []\nrules: []\n"
        val stateFile = File(File(context.noBackupFilesDir, CORE_DIRECTORY), STATE_FILE_NAME)
        val evidence = mutableListOf<MutationEvidence>()
        var profileID: String? = null
        var deleteCommitted = false
        var coreClosed = false

        // This is the exact process owner used by MainActivity and NetpilotVpnService.
        AndroidNetpilotCoreRuntime.ensureInitialized(context)
        var core = CoreControlV1ConnectedTestClient(context) {
            AndroidNetpilotCoreRuntime.ensureInitialized(context)
        }

        try {
            val saveLease = core.stageProfileContent(content)
            val save = mutation(
                core,
                ExecuteRequest.newBuilder()
                    .setSaveProfile(
                        SaveProfileRequest.newBuilder()
                            .setSourceName(sourceName)
                            .setContentDescriptor(saveLease.descriptor)
                            .setInitialRoutingPolicy(core.initialRoutingPolicy(saveLease)),
                    )
                    .build(),
                Operation.OPERATION_SAVE_PROFILE,
                profileContentLease = saveLease,
            )
            val saved = executeReplayQueryAndList(core, save) { first ->
                profileID = first.saveProfile.profileId
            }
            val savedProfileID = requireNotNull(profileID) { "save_profile returned no profile id" }
            assertTrue("save_profile returned an empty profile id", savedProfileID.isNotBlank())
            assertEquals(savedProfileID, saved.saveProfile.profileId)
            val savedWorkspace = core.listProfiles()
            val savedSummary = requireNotNull(
                savedWorkspace.profilesList.singleOrNull { summary -> summary.id == savedProfileID },
            ) { "authoritative profile list omitted saved profile $savedProfileID" }
            assertEquals(sourceName, savedSummary.sourceName)
            assertEquals(
                content,
                core.getProfileContent(
                    savedProfileID,
                    savedSummary.contentSha256,
                ).content,
            )
            evidence += MutationEvidence(save, saved)

            val activate = mutation(
                core,
                ExecuteRequest.newBuilder()
                    .setActivateProfile(
                        ActivateProfileRequest.newBuilder().setProfileId(savedProfileID),
                    )
                    .build(),
                Operation.OPERATION_ACTIVATE_PROFILE,
            )
            val activated = executeReplayQueryAndList(core, activate)
            assertEquals(savedProfileID, activated.activateProfile.profileId)
            val activatedWorkspace = core.listProfiles()
            assertEquals(savedProfileID, activatedWorkspace.activeProfileId)
            assertTrue(
                activatedWorkspace.profilesList.single { summary ->
                    summary.id == savedProfileID
                }.active,
            )
            evidence += MutationEvidence(activate, activated)

            val rename = mutation(
                core,
                ExecuteRequest.newBuilder()
                    .setRenameProfile(
                        RenameProfileRequest.newBuilder()
                            .setProfileId(savedProfileID)
                            .setSourceName(renamedSourceName)
                            .setOwner(core.catalogOwner(savedProfileID)),
                    )
                    .build(),
                Operation.OPERATION_RENAME_PROFILE,
            )
            val renamed = executeReplayQueryAndList(core, rename)
            assertEquals(savedProfileID, renamed.renameProfile.profileId)
            val renamedSummary = core.listProfiles()
                .profilesList
                .single { summary -> summary.id == savedProfileID }
            assertEquals(renamedSourceName, renamedSummary.sourceName)
            assertEquals(
                content,
                core.getProfileContent(
                    savedProfileID,
                    renamedSummary.contentSha256,
                ).content,
            )
            evidence += MutationEvidence(rename, renamed)

            val delete = mutation(
                core,
                ExecuteRequest.newBuilder()
                    .setDeleteProfile(
                        DeleteProfileRequest.newBuilder().setProfileId(savedProfileID).setOwner(core.catalogOwner(savedProfileID)),
                    )
                    .build(),
                Operation.OPERATION_DELETE_PROFILE,
            )
            val deleted = executeReplayQueryAndList(core, delete) {
                deleteCommitted = true
            }
            assertEquals(savedProfileID, deleted.deleteProfile.profileId)
            assertFalse(
                core.listProfiles().profilesList.any { summary ->
                    summary.id == savedProfileID
                },
            )
            evidence += MutationEvidence(delete, deleted)

            assertProductionSnapshot(context, stateFile, evidence.map { it.mutation.ref })

            coreClosed = true
            closeCore(core)

            // A fresh production-shaped owner reopens the same file-backed state in this
            // instrumentation process. This validates owner reload, not Android OS process death.
            val reloadedOwner = productionProcessOwner()
            reloadedOwner.ensureInitialized(context)
            coreClosed = false
            core = CoreControlV1ConnectedTestClient(context) {
                reloadedOwner.ensureInitialized(context)
            }

            evidence.forEach { recovered ->
                assertRecoveredQueryReplayAndList(core, recovered)
            }
            assertFalse(
                core.listProfiles().profilesList.any { summary ->
                    summary.id == savedProfileID
                },
            )
            assertProductionSnapshot(context, stateFile, evidence.map { it.mutation.ref })
        } finally {
            if (coreClosed) {
                runCatching {
                    val recoveryOwner = productionProcessOwner()
                    recoveryOwner.ensureInitialized(context)
                    core = CoreControlV1ConnectedTestClient(context) {
                        recoveryOwner.ensureInitialized(context)
                    }
                    coreClosed = false
                }
            }
            if (!deleteCommitted && !coreClosed) {
                profileID?.let { savedProfileID ->
                    runCatching {
                        core.deleteProfile(savedProfileID)
                    }
                }
            }
        }
    }

    private fun executeReplayQueryAndList(
        core: CoreControlV1ConnectedTestClient,
        mutation: TypedMutation,
        afterFirstExecute: (ExecuteResponse) -> Unit = {},
    ): ExecuteResponse {
        val first = core.execute(mutation.envelope)
        afterFirstExecute(first)
        val receipt = receipt(first, mutation.ref.operation)
        assertCommittedReceipt(mutation.ref, receipt)
        if (mutation.envelope.hasProfileContentLease()) {
            core.releaseProfileContent(mutation.envelope.profileContentLease)
        }

        val replay = core.execute(core.replayEnvelope(mutation.envelope))
        assertEquals("execute replay changed the durable typed outcome", first, replay)

        val query = core.queryMutation(
            QueryMutationRequest.newBuilder().setRef(mutation.ref).build(),
        )
        assertQueryMatches(receipt, committedProfileID(first, mutation.ref.operation), query)
        assertEquals(receipt, findCommittedReceipt(core, mutation.ref))
        return first
    }

    private fun assertRecoveredQueryReplayAndList(
        core: CoreControlV1ConnectedTestClient,
        evidence: MutationEvidence,
    ) {
        val expectedReceipt = receipt(evidence.firstResponse, evidence.mutation.ref.operation)
        val query = core.queryMutation(
            QueryMutationRequest.newBuilder().setRef(evidence.mutation.ref).build(),
        )
        assertQueryMatches(
            expectedReceipt,
            committedProfileID(evidence.firstResponse, evidence.mutation.ref.operation),
            query,
        )
        assertEquals(
            "execute after owner reload did not replay the persisted outcome",
            evidence.firstResponse,
            core.execute(core.replayEnvelope(evidence.mutation.envelope)),
        )
        assertEquals(expectedReceipt, findCommittedReceipt(core, evidence.mutation.ref))
    }

    private fun assertQueryMatches(
        receipt: MutationReceipt,
        committedProfileID: String,
        query: QueryMutationResponse,
    ) {
        assertEquals(receipt, query.receipt)
        assertTrue("committed query omitted its compact profile identity", query.hasCommittedProfileId())
        assertEquals(committedProfileID, query.committedProfileId)
        assertFalse("committed query invented a terminal error", query.hasTerminalError())
    }

    private fun committedProfileID(response: ExecuteResponse, operation: Operation): String =
        when (operation) {
            Operation.OPERATION_SAVE_PROFILE -> response.saveProfile.profileId
            Operation.OPERATION_ACTIVATE_PROFILE -> response.activateProfile.profileId
            Operation.OPERATION_RENAME_PROFILE -> response.renameProfile.profileId
            Operation.OPERATION_DELETE_PROFILE -> response.deleteProfile.profileId
            else -> error("unsupported mutation operation $operation")
        }

    private fun receipt(response: ExecuteResponse, operation: Operation): MutationReceipt =
        when (operation) {
            Operation.OPERATION_SAVE_PROFILE -> response.saveProfile.mutation
            Operation.OPERATION_ACTIVATE_PROFILE -> response.activateProfile.mutation
            Operation.OPERATION_RENAME_PROFILE -> response.renameProfile.mutation
            Operation.OPERATION_DELETE_PROFILE -> response.deleteProfile.mutation
            else -> error("unsupported mutation operation $operation")
        }

    private fun assertCommittedReceipt(ref: MutationRef, receipt: MutationReceipt) {
        assertEquals(ref, receipt.ref)
        assertEquals(MutationState.MUTATION_STATE_COMMITTED, receipt.state)
        canonicalCoreStateVersion(
            present = receipt.hasStateVersion(),
            version = receipt.stateVersion,
            field = "mutation.state_version",
        )
        assertTrue("committed receipt omitted terminal time", receipt.terminalUnixMs > 0)
    }

    private fun findCommittedReceipt(
        core: CoreControlV1ConnectedTestClient,
        ref: MutationRef,
    ): MutationReceipt {
        var pageToken = ""
        var pages = 0
        do {
            val page = core.listMutations(
                ListMutationsRequest.newBuilder()
                    .addStates(MutationState.MUTATION_STATE_COMMITTED)
                    .setPageSize(MAX_LIST_PAGE_SIZE)
                    .setPageToken(pageToken)
                    .build(),
            )
            assertTrue("mutation list omitted its dedupe floor", page.dedupeFloorUnixMs > 0)
            canonicalCoreStateVersion(
                present = page.hasSnapshotVersion(),
                version = page.snapshotVersion,
                field = "list_mutations.snapshot_version",
            )
            assertTrue("mutation list omitted its snapshot time", page.snapshotUnixMs > 0)
            page.mutationsList.firstOrNull { receipt -> receipt.ref == ref }?.let { return it }
            pageToken = page.nextPageToken
            pages += 1
            assertTrue("mutation list pagination did not terminate", pages <= MAX_LIST_PAGES)
        } while (pageToken.isNotEmpty())
        throw AssertionError("durable mutation list omitted ${ref.logicalId}")
    }

    private fun assertProductionSnapshot(
        context: Context,
        stateFile: File,
        refs: List<MutationRef>,
    ) {
        val expectedDirectory = File(context.noBackupFilesDir, CORE_DIRECTORY).canonicalFile
        assertEquals(expectedDirectory, stateFile.parentFile?.canonicalFile)
        assertTrue("production Core snapshot is missing from noBackupFilesDir", stateFile.isFile)
        assertTrue("production Core snapshot is empty", stateFile.length() > 0)
        assertFalse(
            "production Core snapshot resolved beneath filesDir",
            stateFile.canonicalPath.startsWith(context.filesDir.canonicalPath + File.separator),
        )

        SQLiteDatabase.openDatabase(
            stateFile.absolutePath, null, SQLiteDatabase.OPEN_READONLY or SQLiteDatabase.NO_LOCALIZED_COLLATORS,
            { throw IllegalStateException("unable to read the retained Core database") },
        ).use { database ->
            assertTrue(database.isReadOnly)
            for (ref in refs) {
                database.rawQuery("SELECT fingerprint, state FROM core_mutation_journal WHERE logical_id = ?",
                    arrayOf(ref.logicalId)).use { row ->
                    assertTrue("SQLite journal omitted ${ref.logicalId}", row.moveToFirst())
                    assertEquals(ref.payloadFingerprint, row.getString(0))
                    assertEquals("committed", row.getString(1))
                    assertFalse(row.moveToNext())
                }
            }
        }

        val filesDirCopies = context.filesDir
            .walkTopDown()
            .filter { candidate ->
                candidate.isFile &&
                    candidate.name in setOf(STATE_FILE_NAME, "$STATE_FILE_NAME-wal", "$STATE_FILE_NAME-shm", "netpilot-state.json", "netpilot-state.json.prev")
            }
            .toList()
        assertTrue(
            "Core snapshot must not have a filesDir copy: ${filesDirCopies.map(File::getAbsolutePath)}",
            filesDirCopies.isEmpty(),
        )
    }

    private fun closeCore(core: CoreControlV1ConnectedTestClient) {
        assertEquals(CoreLifecycleState.CORE_LIFECYCLE_STATE_CLOSED, core.closeCore().state)
    }

    private fun productionProcessOwner(): AndroidProcessCoreRuntime<Context> =
        AndroidProcessCoreRuntime { candidate ->
            val appContext = candidate.applicationContext
            AndroidCoreInitializer(
                dataDirProvider = {
                    File(appContext.noBackupFilesDir, CORE_DIRECTORY).absolutePath
                },
                setupRuntime = { NetpilotRuntime.setup(appContext) },
                lifecycle = AndroidBinaryCoreLifecycleClient(
                    executeCoreControlV1 = Netpilot::executeCoreControlV1,
                ),
            )
        }

    private fun mutation(
        core: CoreControlV1ConnectedTestClient,
        request: ExecuteRequest,
        operation: Operation,
        profileContentLease: ProfileContentLease? = null,
    ): TypedMutation = TypedMutation(
        core.mutationEnvelope(
            request,
            operation,
            recoveryHorizonMs = RECOVERY_HORIZON_MS,
            profileContentLease = profileContentLease,
        ),
    )

    private data class TypedMutation(
        val envelope: app.netpilot.contract.v1.RequestEnvelope,
    ) {
        val ref: MutationRef
            get() = envelope.mutationRef
    }

    private data class MutationEvidence(
        val mutation: TypedMutation,
        val firstResponse: ExecuteResponse,
    )

    private companion object {
        const val CORE_DIRECTORY = "netpilot"
        const val STATE_FILE_NAME = "netpilot-runtime-history.sqlite3"
        const val RECOVERY_HORIZON_MS = 30L * 24 * 60 * 60 * 1_000
        const val MAX_LIST_PAGE_SIZE = 256
        const val MAX_LIST_PAGES = 32
    }
}
