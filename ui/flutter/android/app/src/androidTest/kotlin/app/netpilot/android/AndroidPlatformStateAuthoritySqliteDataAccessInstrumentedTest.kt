package app.netpilot.android

import android.content.ContentValues
import android.database.sqlite.SQLiteDatabase
import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
import java.security.MessageDigest
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith

@RunWith(AndroidJUnit4::class)
class AndroidPlatformStateAuthoritySqliteDataAccessInstrumentedTest {
    private val context = InstrumentationRegistry.getInstrumentation().targetContext

    @Test
    fun fullArtifactTableAtomicallyReplacesReleasedContentBeforeWritingItsSuccessor() =
        withDatabase { db, access ->
            val initialArtifacts = (0 until ARTIFACT_CAPACITY).map(::artifact)
            val replacement = artifact(ARTIFACT_CAPACITY)
            val current = authority(
                generation = 1,
                epoch = 1,
                artifacts = initialArtifacts,
            )
            val candidate = authority(
                generation = 2,
                epoch = 2,
                artifacts = initialArtifacts.drop(1) + replacement,
            )
            val install = AndroidPlatformStateAuthorityInstall(
                authority = current,
                artifactWrites = initialArtifacts.map(ArtifactFixture::write),
            )
            val commit = AndroidPlatformStateAuthorityCommit(
                expectedHostStateVersion = current.hostStateVersion,
                expectedArtifactFence = AndroidTunnelArtifactLifecycle.ownerFence(
                    current.host.artifactLifecycle,
                ),
                authority = candidate,
                artifactWrites = listOf(replacement.write),
            )

            transaction(db) {
                access.insertInitial(
                    AndroidPlatformStateAuthoritySqlRowCodec.encode(install.authority),
                    install.artifactWrites,
                )
            }
            assertEquals(ARTIFACT_CAPACITY.toLong(), artifactCount(db))

            val committed = transaction(db) {
                access.updateExpected(
                    expectedVersion = commit.expectedHostStateVersion,
                    expectedArtifactFence = commit.expectedArtifactFence,
                    rows = AndroidPlatformStateAuthoritySqlRowCodec.encode(commit.authority),
                    artifactWrites = commit.artifactWrites,
                )
            }

            assertTrue(committed)
            assertEquals(ARTIFACT_CAPACITY.toLong(), artifactCount(db))
            assertNull(access.readArtifact(initialArtifacts.first().write.identity))
            assertArrayEquals(
                replacement.write.bytes(),
                access.readArtifact(replacement.write.identity),
            )
            assertEquals(
                candidate,
                AndroidPlatformStateAuthoritySqlRowCodec.decode(requireNotNull(access.readRows())),
            )
        }

    @Test
    fun impossibleFinalCapacityRollsBackEveryReleasedPinAndCandidateWrite() =
        withDatabase { db, access ->
            val initialArtifacts = (0 until ARTIFACT_CAPACITY).map(::artifact)
            val extra = artifact(ARTIFACT_CAPACITY)
            val current = authority(
                generation = 1,
                epoch = 1,
                artifacts = initialArtifacts,
            )
            val impossible = authority(
                generation = 2,
                epoch = 2,
                artifacts = initialArtifacts + extra,
            )
            val install = AndroidPlatformStateAuthorityInstall(
                authority = current,
                artifactWrites = initialArtifacts.map(ArtifactFixture::write),
            )
            val commit = AndroidPlatformStateAuthorityCommit(
                expectedHostStateVersion = current.hostStateVersion,
                expectedArtifactFence = AndroidTunnelArtifactLifecycle.ownerFence(
                    current.host.artifactLifecycle,
                ),
                authority = impossible,
                artifactWrites = listOf(extra.write),
            )
            val impossibleRows = AndroidPlatformStateAuthoritySqlRowCodec.encode(commit.authority)
            assertEquals(
                ARTIFACT_CAPACITY + 1,
                impossibleRows.artifactLifecycle.descriptorPins.size,
            )
            transaction(db) {
                access.insertInitial(
                    AndroidPlatformStateAuthoritySqlRowCodec.encode(install.authority),
                    install.artifactWrites,
                )
            }

            assertThrows(AndroidPlatformStateStoreValidationException::class.java) {
                transaction(db) {
                    access.updateExpected(
                        expectedVersion = commit.expectedHostStateVersion,
                        expectedArtifactFence = commit.expectedArtifactFence,
                        rows = impossibleRows,
                        artifactWrites = commit.artifactWrites,
                    )
                }
            }

            assertFalse(db.inTransaction())
            assertEquals(ARTIFACT_CAPACITY.toLong(), artifactCount(db))
            assertNull(access.readArtifact(extra.write.identity))
            initialArtifacts.forEach { fixture ->
                assertArrayEquals(fixture.write.bytes(), access.readArtifact(fixture.write.identity))
            }
            assertEquals(
                current,
                AndroidPlatformStateAuthoritySqlRowCodec.decode(requireNotNull(access.readRows())),
            )
        }

    @Test
    fun reclaimFailureRollsBackPendingPermissionCascadeAndExactStartOwnership() =
        withDatabase { db, access ->
            val initialArtifacts = (0 until ARTIFACT_CAPACITY).map(::artifact)
            val extra = artifact(ARTIFACT_CAPACITY)
            val current = pendingPermissionAuthority(initialArtifacts)
            val impossible = current.copy(
                host = current.host.copy(
                    version = AndroidHostStateVersion(HOST_LINEAGE, 2),
                    artifactLifecycle = current.host.artifactLifecycle.copy(
                        epoch = current.host.artifactLifecycle.epoch + 1,
                        retainedArtifacts = current.host.artifactLifecycle.retainedArtifacts +
                            extra.descriptor,
                    ),
                ),
            )
            val install = AndroidPlatformStateAuthorityInstall(
                authority = current,
                artifactWrites = initialArtifacts.map(ArtifactFixture::write),
            )
            val commit = AndroidPlatformStateAuthorityCommit(
                expectedHostStateVersion = current.hostStateVersion,
                expectedArtifactFence = AndroidTunnelArtifactLifecycle.ownerFence(
                    current.host.artifactLifecycle,
                ),
                authority = impossible,
                artifactWrites = listOf(extra.write),
            )
            val impossibleRows = AndroidPlatformStateAuthoritySqlRowCodec.encode(commit.authority)
            assertEquals(
                ARTIFACT_CAPACITY + 1,
                impossibleRows.artifactLifecycle.descriptorPins.size,
            )
            transaction(db) {
                access.insertInitial(
                    AndroidPlatformStateAuthoritySqlRowCodec.encode(install.authority),
                    install.artifactWrites,
                )
            }

            assertThrows(AndroidPlatformStateStoreValidationException::class.java) {
                transaction(db) {
                    access.updateExpected(
                        expectedVersion = commit.expectedHostStateVersion,
                        expectedArtifactFence = commit.expectedArtifactFence,
                        rows = impossibleRows,
                        artifactWrites = commit.artifactWrites,
                    )
                }
            }

            assertEquals(1L, tableCount(db, "tunnel_session"))
            assertEquals(1L, tableCount(db, "vpn_permission_requests"))
            assertEquals(1L, tableCount(db, "host_command_effects"))
            assertEquals(1L, tableCount(db, "host_command_effect_manifests"))
            assertEquals(1L, tableCount(db, "host_lifecycle_ownership"))
            assertEquals(ARTIFACT_CAPACITY.toLong(), artifactCount(db))
            assertEquals(
                current,
                AndroidPlatformStateAuthoritySqlRowCodec.decode(requireNotNull(access.readRows())),
            )
        }

    @Test
    fun dualHistoryFloorCasSurvivesReopenAndRejectsCommandOrEffectRevival() {
        val oldCommand = historyCommand(index = 1, createdUnixMs = HISTORY_OLD_COMMAND_CREATED)
        val oldEffect = terminalHistoryEffect(
            commandRef = oldCommand.ref,
            ordinal = 1,
            createdUnixMs = HISTORY_OLD_EFFECT_CREATED,
            index = 1,
        )
        val retainedCommand = historyCommand(
            index = 2,
            createdUnixMs = HISTORY_RETAINED_COMMAND_CREATED,
        )
        val retainedEffect = terminalHistoryEffect(
            commandRef = retainedCommand.ref,
            ordinal = 1,
            createdUnixMs = HISTORY_RETAINED_EFFECT_CREATED,
            index = 2,
        )
        val current = historyAuthority(
            generation = 1,
            commands = linkedMapOf(
                oldCommand.ref.logicalID to oldCommand,
                retainedCommand.ref.logicalID to retainedCommand,
            ),
            effects = linkedMapOf(
                oldCommand.ref.logicalID to listOf(oldEffect),
                retainedCommand.ref.logicalID to listOf(retainedEffect),
            ),
            commandFloorUnixMs = 1,
            effectFloorUnixMs = 0,
        )
        val candidate = historyAuthority(
            generation = 2,
            commands = mapOf(retainedCommand.ref.logicalID to retainedCommand),
            effects = mapOf(retainedCommand.ref.logicalID to listOf(retainedEffect)),
            commandFloorUnixMs = oldCommand.createdUnixMs,
            effectFloorUnixMs = oldEffect.createdUnixMs,
        )
        val schema = AndroidPlatformStateSqliteSchema.readCanonicalSQL(context)
        val databaseFile = context.cacheDir.resolve(
            "authority-history-floor-${System.nanoTime()}.db",
        )

        try {
            SQLiteDatabase.openOrCreateDatabase(databaseFile, null).use { db ->
                db.execSQL("PRAGMA foreign_keys = ON")
                AndroidPlatformStateSqliteSchema.create(db, schema)
                db.version = AndroidPlatformStateSqliteSchema.DATABASE_VERSION
                val access = AndroidPlatformStateAuthoritySqliteDataAccess(db)
                transaction(db) {
                    access.insertInitial(
                        AndroidPlatformStateAuthoritySqlRowCodec.encode(current),
                        emptyList(),
                    )
                }

                val committed = transaction(db) {
                    access.updateExpected(
                        expectedVersion = current.hostStateVersion,
                        expectedArtifactFence = AndroidTunnelArtifactLifecycle.ownerFence(
                            current.host.artifactLifecycle,
                        ),
                        rows = AndroidPlatformStateAuthoritySqlRowCodec.encode(candidate),
                        artifactWrites = emptyList(),
                    )
                }

                assertTrue(committed)
                assertEquals(candidate, decodeAuthority(access))
                assertEquals(1L, tableCount(db, "host_commands"))
                assertEquals(1L, tableCount(db, "host_command_effects"))
            }

            SQLiteDatabase.openDatabase(
                databaseFile.absolutePath,
                null,
                SQLiteDatabase.OPEN_READWRITE,
            ).use { db ->
                db.execSQL("PRAGMA foreign_keys = ON")
                AndroidPlatformStateSqliteSchema.validate(db, schema)
                val access = AndroidPlatformStateAuthoritySqliteDataAccess(db)
                val reopened = decodeAuthority(access)
                assertEquals(candidate, reopened)
                assertEquals(oldCommand.createdUnixMs, reopened.host.dedupeFloorUnixMs)
                assertEquals(oldEffect.createdUnixMs, reopened.host.effectHistoryFloorUnixMs)
                assertEquals(1L, tableCount(db, "host_commands"))
                assertEquals(1L, tableCount(db, "host_command_effect_manifests"))
                assertEquals(1L, tableCount(db, "host_command_effects"))
                assertFalse(db.rawQuery("PRAGMA foreign_key_check", null).use { it.moveToFirst() })

                val currentRows = AndroidPlatformStateAuthoritySqlRowCodec.encode(current)
                val retainedRows = AndroidPlatformStateAuthoritySqlRowCodec.encode(candidate)
                val commandRevivalRows = currentRows.copy(
                    base = currentRows.base.copy(
                        meta = retainedRows.base.meta.copy(hostGeneration = 3),
                    ),
                    artifactLifecycle = retainedRows.artifactLifecycle,
                )
                val commandRevival = assertThrows(
                    AndroidPlatformStateAuthoritySqlRowsException::class.java,
                ) {
                    transaction(db) {
                        access.updateExpected(
                            expectedVersion = candidate.hostStateVersion,
                            expectedArtifactFence = AndroidTunnelArtifactLifecycle.ownerFence(
                                candidate.host.artifactLifecycle,
                            ),
                            rows = commandRevivalRows,
                            artifactWrites = emptyList(),
                        )
                    }
                }
                val commandRevivalMessages = failureMessages(commandRevival)
                assertTrue(
                    commandRevivalMessages,
                    commandRevivalMessages.contains(
                        "host command is older than the dedupe floor",
                    ),
                )

                val revivedOldEffect = terminalHistoryEffect(
                    commandRef = retainedCommand.ref,
                    ordinal = 2,
                    createdUnixMs = oldEffect.createdUnixMs,
                    index = 1,
                )
                val effectRevivalHostRows = AndroidHostDurableSqlRowsCodec.encode(
                    AndroidHostDurableSqlProjection(
                        commands = mapOf(retainedCommand.ref.logicalID to retainedCommand),
                        effectHistories = mapOf(
                            retainedCommand.ref.logicalID to listOf(
                                retainedEffect,
                                revivedOldEffect,
                            ),
                        ),
                        lifecycleOwnership = candidate.host.lifecycleOwnership,
                    ),
                )
                val effectRevivalRows = retainedRows.copy(
                    base = retainedRows.base.copy(
                        meta = retainedRows.base.meta.copy(hostGeneration = 3),
                    ),
                    host = effectRevivalHostRows,
                )
                val effectRevival = assertThrows(
                    AndroidPlatformStateAuthoritySqlRowsException::class.java,
                ) {
                    transaction(db) {
                        access.updateExpected(
                            expectedVersion = candidate.hostStateVersion,
                            expectedArtifactFence = AndroidTunnelArtifactLifecycle.ownerFence(
                                candidate.host.artifactLifecycle,
                            ),
                            rows = effectRevivalRows,
                            artifactWrites = emptyList(),
                        )
                    }
                }
                val effectRevivalMessages = failureMessages(effectRevival)
                assertTrue(
                    effectRevivalMessages,
                    effectRevivalMessages.contains(
                        "effect history is at or below its eviction floor",
                    ),
                )

                assertEquals(candidate, decodeAuthority(access))
                assertEquals(2L, scalarLong(db, "SELECT host_generation FROM platform_meta"))
                assertEquals(
                    oldCommand.createdUnixMs,
                    scalarLong(db, "SELECT dedupe_floor_unix_ms FROM platform_meta"),
                )
                assertEquals(
                    oldEffect.createdUnixMs,
                    scalarLong(db, "SELECT effect_history_floor_unix_ms FROM platform_meta"),
                )
                assertEquals(1L, tableCount(db, "host_commands"))
                assertEquals(1L, tableCount(db, "host_command_effects"))
                assertFalse(db.rawQuery("PRAGMA foreign_key_check", null).use { it.moveToFirst() })
            }
        } finally {
            listOf("", "-journal", "-wal", "-shm").forEach { suffix ->
                databaseFile.parentFile?.resolve(databaseFile.name + suffix)?.delete()
            }
        }
    }

    @Test
    fun authoritativeHostEffectReaderRejectsWrongStorageTypesAndNonCanonicalBoolean() {
        val corruptions = listOf(
            Triple(
                "kind",
                ContentValues().apply { put("kind", byteArrayOf(1)) },
                "kind is not stored as SQLite TEXT",
            ),
            Triple(
                "attempt",
                ContentValues().apply { put("attempt", byteArrayOf(1)) },
                "attempt is not stored as SQLite INTEGER",
            ),
            Triple(
                "last_proof_permission_result",
                ContentValues().apply { put("last_proof_permission_result", byteArrayOf(1)) },
                "last_proof_permission_result is not stored as SQLite INTEGER",
            ),
            Triple(
                "last_proof_permission_result",
                ContentValues().apply { put("last_proof_permission_result", 4_294_967_297L) },
                "last_proof_permission_result is not a SQLite boolean: 4294967297",
            ),
        )
        corruptions.forEachIndexed { index, (column, values, expectedMessage) ->
            withDatabase { db, access ->
                val command = historyCommand(
                    index = 100 + index,
                    createdUnixMs = HISTORY_RETAINED_COMMAND_CREATED + index,
                )
                val effect = terminalHistoryEffect(
                    commandRef = command.ref,
                    ordinal = 1,
                    createdUnixMs = HISTORY_RETAINED_EFFECT_CREATED + index,
                    index = 100 + index,
                )
                val authority = historyAuthority(
                    generation = 1,
                    commands = mapOf(command.ref.logicalID to command),
                    effects = mapOf(command.ref.logicalID to listOf(effect)),
                    commandFloorUnixMs = 1,
                    effectFloorUnixMs = 1,
                )
                transaction(db) {
                    access.insertInitial(
                        AndroidPlatformStateAuthoritySqlRowCodec.encode(authority),
                        emptyList(),
                    )
                }
                val validRows = requireNotNull(access.readRows())
                assertEquals(effect.effectID, validRows.host.effects.single().effectID)
                assertEquals(authority, AndroidPlatformStateAuthoritySqlRowCodec.decode(validRows))

                db.execSQL("PRAGMA ignore_check_constraints = ON")
                try {
                    val changed = db.update(
                        "host_command_effects",
                        values,
                        "effect_id = ?",
                        arrayOf(effect.effectID),
                    )
                    assertEquals(1, changed)
                } finally {
                    db.execSQL("PRAGMA ignore_check_constraints = OFF")
                }

                val failure = assertThrows(AndroidHostDurableSqliteDataAccessException::class.java) {
                    access.readRows()
                }
                val messages = failureMessages(failure)
                assertTrue(messages, messages.contains(expectedMessage))
            }
        }
    }

    @Test
    fun differentialAdmissionRejectsForgedManifestCardinalityWithoutPublishingAnyProjection() =
        withDatabase { db, access ->
            val current = authority(generation = 1, epoch = 1, artifacts = emptyList())
            val createdUnixMs = COMMAND_CREATED + 2_000_000L
            val expiresUnixMs = createdUnixMs + 60_000L
            val ref = AndroidHostCommandRef(
                logicalID = "m1:$createdUnixMs:$expiresUnixMs:${"f".repeat(32)}",
                operation = AndroidHostCommandOperation.StartTunnel,
                payloadFingerprint = EMPTY_OBJECT_FINGERPRINT,
                createdUnixMs = createdUnixMs,
                expiresUnixMs = expiresUnixMs,
            )
            val command = AndroidHostCommandRecord(
                ref = ref,
                canonicalPayload = "{}",
                phase = AndroidHostCommandPhase.Preparing,
                state = AndroidHostCommandState.Running,
                createdUnixMs = createdUnixMs,
                updatedUnixMs = createdUnixMs,
                terminalUnixMs = null,
                targetSession = SESSION_CURSOR,
            )
            val transition = AndroidPlatformStateAuthorityTransitionPolicy.reserveStart(
                current = current,
                command = command,
                prepareEffectID = AndroidPlatformHostCommandIdentityPolicy.effectID(ref, 1),
                nowUnixMs = createdUnixMs + 1,
            ) as AndroidPlatformStateAuthorityTransition.Commit
            val admission = requireNotNull(
                AndroidPlatformStateAppendAdmissionPolicy.classify(
                    current,
                    transition.transaction,
                ),
            )
            val expectedRows = AndroidPlatformStateAuthoritySqlRowCodec.encode(current)
            val candidateRows = AndroidPlatformStateAuthoritySqlRowCodec.encode(
                transition.transaction.authority,
            )
            val forgedRows = candidateRows.copy(
                host = candidateRows.host.copy(
                    effectManifests = candidateRows.host.effectManifests.map { manifest ->
                        if (manifest.command.logicalID == ref.logicalID) {
                            manifest.copy(effectCount = 2, lastOrdinal = 2)
                        } else {
                            manifest
                        }
                    },
                ),
            )
            assertEquals(1, candidateRows.host.effects.count { it.command.logicalID == ref.logicalID })
            assertEquals(
                2L,
                forgedRows.host.effectManifests.single {
                    it.command.logicalID == ref.logicalID
                }.effectCount,
            )
            transaction(db) { access.insertInitial(expectedRows, emptyList()) }

            val failure = assertThrows(AndroidHostDurableSqlRowsException::class.java) {
                transaction(db) {
                    access.appendAdmissionExpected(
                        expectedVersion = current.hostStateVersion,
                        expectedArtifactFence = AndroidTunnelArtifactLifecycle.ownerFence(
                            current.host.artifactLifecycle,
                        ),
                        expectedRows = expectedRows,
                        rows = forgedRows,
                        admission = admission,
                    )
                }
            }

            assertTrue(
                failureMessages(failure),
                failureMessages(failure).contains(
                    "append admission effect history does not match its manifest",
                ),
            )
            assertEquals(current, decodeAuthority(access))
            assertEquals(
                current.hostStateVersion.generation,
                scalarLong(db, "SELECT host_generation FROM platform_meta WHERE singleton = 1"),
            )
            assertEquals(0L, scalarLong(
                db,
                "SELECT count(*) FROM host_commands WHERE logical_id = '${ref.logicalID}'",
            ))
            assertEquals(0L, scalarLong(
                db,
                "SELECT count(*) FROM host_command_effect_manifests " +
                    "WHERE command_logical_id = '${ref.logicalID}'",
            ))
            assertEquals(0L, scalarLong(
                db,
                "SELECT count(*) FROM host_command_effects " +
                    "WHERE command_logical_id = '${ref.logicalID}'",
            ))
            assertEquals(1L, tableCount(db, "host_lifecycle_ownership"))
            assertEquals(1L, tableCount(db, "artifact_lifecycle_state"))
        }

    @Test
    fun differentialAdmissionRejectsUnsealedRetainedManifestTamperInConstantTime() =
        withDatabase { db, access ->
            val retained = historyCommand(
                index = 7,
                createdUnixMs = HISTORY_RETAINED_COMMAND_CREATED,
            )
            val current = historyAuthority(
                generation = 1,
                commands = mapOf(retained.ref.logicalID to retained),
                effects = mapOf(retained.ref.logicalID to emptyList()),
                commandFloorUnixMs = 1,
                effectFloorUnixMs = 1,
            )
            val fixture = startAdmissionFixture(current, index = 7)
            transaction(db) { access.insertInitial(fixture.expectedRows, emptyList()) }

            db.execSQL(
                "UPDATE host_command_effect_manifests SET effect_count = 1, last_ordinal = 1 " +
                    "WHERE command_logical_id = '${retained.ref.logicalID}'",
            )
            assertTrue(
                scalarLong(db, "SELECT mutation_revision FROM host_history_cardinality") !=
                    scalarLong(db, "SELECT sealed_revision FROM host_history_cardinality"),
            )

            val failure = assertThrows(AndroidHostDurableSqliteDataAccessException::class.java) {
                transaction(db) {
                    access.appendAdmissionExpected(
                        current.hostStateVersion,
                        AndroidTunnelArtifactLifecycle.ownerFence(current.host.artifactLifecycle),
                        fixture.expectedRows,
                        fixture.candidateRows,
                        fixture.admission,
                    )
                }
            }
            assertTrue(
                failureMessages(failure),
                failureMessages(failure).contains("changed outside their sealed Authority transaction"),
            )
            assertEquals(1L, scalarLong(db, "SELECT host_generation FROM platform_meta"))
            assertEquals(
                0L,
                scalarLong(
                    db,
                    "SELECT count(*) FROM host_commands " +
                        "WHERE logical_id = '${fixture.commandLogicalID}'",
                ),
            )
        }

    @Test
    fun differentialAdmissionRejectsAfterInsertEffectTamperAndRollsBackSeal() =
        withDatabase { db, access ->
            val current = authority(generation = 1, epoch = 1, artifacts = emptyList())
            val fixture = startAdmissionFixture(current, index = 8)
            transaction(db) { access.insertInitial(fixture.expectedRows, emptyList()) }
            db.execSQL(
                "CREATE TRIGGER tamper_appended_effect AFTER INSERT ON host_command_effects " +
                    "WHEN NEW.command_logical_id = '${fixture.commandLogicalID}' " +
                    "BEGIN UPDATE host_command_effects " +
                    "SET updated_unix_ms = updated_unix_ms + 1 " +
                    "WHERE effect_id = NEW.effect_id; END",
            )

            assertThrows(AndroidHostDurableSqliteDataAccessException::class.java) {
                transaction(db) {
                    access.appendAdmissionExpected(
                        current.hostStateVersion,
                        AndroidTunnelArtifactLifecycle.ownerFence(current.host.artifactLifecycle),
                        fixture.expectedRows,
                        fixture.candidateRows,
                        fixture.admission,
                    )
                }
            }

            assertEquals(current, decodeAuthority(access))
            assertEquals(
                scalarLong(db, "SELECT mutation_revision FROM host_history_cardinality"),
                scalarLong(db, "SELECT sealed_revision FROM host_history_cardinality"),
            )
            assertEquals(
                0L,
                scalarLong(
                    db,
                    "SELECT count(*) FROM host_command_effects " +
                        "WHERE command_logical_id = '${fixture.commandLogicalID}'",
                ),
            )
        }

    private fun authority(
        generation: Long,
        epoch: Long,
        artifacts: List<ArtifactFixture>,
    ): AndroidPlatformStateAuthority {
        val lifecycle = AndroidTunnelArtifactLifecycle.restoreStopped(
            cursor = SESSION_CURSOR,
            retainedArtifacts = artifacts.mapTo(linkedSetOf(), ArtifactFixture::descriptor),
            epoch = epoch,
        )
        return AndroidPlatformStateAuthority(
            host = AndroidHostDurableAggregate(
                version = AndroidHostStateVersion(HOST_LINEAGE, generation),
                commands = emptyMap(),
                effectHistories = emptyMap(),
                lifecycleOwnership = AndroidHostLifecycleOwnershipSnapshot(null, null),
                artifactLifecycle = lifecycle,
                tunnelPhase = AndroidTunnelSessionPhase.Stopped,
                dedupeFloorUnixMs = 1,
            ),
            tunnelSession = AndroidTunnelSession(
                phase = AndroidTunnelSessionPhase.Stopped,
                ref = SESSION_CURSOR.ref,
                revision = SESSION_CURSOR.revision,
                config = null,
                configHash = null,
                profileID = null,
                smartRouting = null,
                clashPort = null,
                updatedAt = SESSION_CURSOR.updatedUnixMs,
            ),
            corruptTunnelSnapshot = null,
            preferences = AndroidPlatformPreferences("zh-CN", true, 1),
            permissionRequests = emptyList(),
            dedupeFloorUnixMs = 1,
        )
    }

    private fun startAdmissionFixture(
        current: AndroidPlatformStateAuthority,
        index: Int,
    ): StartAdmissionFixture {
        val createdUnixMs = COMMAND_CREATED + 2_000_000L + index * 100_000L
        val expiresUnixMs = createdUnixMs + 60_000L
        val ref = AndroidHostCommandRef(
            logicalID = "m1:$createdUnixMs:$expiresUnixMs:${hex(index + 32, 32)}",
            operation = AndroidHostCommandOperation.StartTunnel,
            payloadFingerprint = EMPTY_OBJECT_FINGERPRINT,
            createdUnixMs = createdUnixMs,
            expiresUnixMs = expiresUnixMs,
        )
        val command = AndroidHostCommandRecord(
            ref = ref,
            canonicalPayload = "{}",
            phase = AndroidHostCommandPhase.Preparing,
            state = AndroidHostCommandState.Running,
            createdUnixMs = createdUnixMs,
            updatedUnixMs = createdUnixMs,
            terminalUnixMs = null,
            targetSession = SESSION_CURSOR,
        )
        val transition = AndroidPlatformStateAuthorityTransitionPolicy.reserveStart(
            current = current,
            command = command,
            prepareEffectID = AndroidPlatformHostCommandIdentityPolicy.effectID(ref, 1),
            nowUnixMs = createdUnixMs + 1,
        ) as AndroidPlatformStateAuthorityTransition.Commit
        return StartAdmissionFixture(
            commandLogicalID = ref.logicalID,
            expectedRows = AndroidPlatformStateAuthoritySqlRowCodec.encode(current),
            candidateRows = AndroidPlatformStateAuthoritySqlRowCodec.encode(
                transition.transaction.authority,
            ),
            admission = requireNotNull(
                AndroidPlatformStateAppendAdmissionPolicy.classify(
                    current,
                    transition.transaction,
                ),
            ),
        )
    }

    private fun historyAuthority(
        generation: Long,
        commands: Map<String, AndroidHostCommandRecord>,
        effects: Map<String, List<AndroidHostCommandEffect>>,
        commandFloorUnixMs: Long,
        effectFloorUnixMs: Long,
    ): AndroidPlatformStateAuthority {
        val base = authority(generation = generation, epoch = generation, artifacts = emptyList())
        return base.copy(
            host = base.host.copy(
                commands = commands,
                effectHistories = effects,
                dedupeFloorUnixMs = commandFloorUnixMs,
                effectHistoryFloorUnixMs = effectFloorUnixMs,
            ),
            dedupeFloorUnixMs = commandFloorUnixMs,
        )
    }

    private fun historyCommand(
        index: Int,
        createdUnixMs: Long,
    ): AndroidHostCommandRecord {
        val ref = AndroidHostCommandRef(
            logicalID = "m1:$createdUnixMs:${createdUnixMs + 1_000_000}:${hex(index, 32)}",
            operation = AndroidHostCommandOperation.UpdateUiPreferences,
            payloadFingerprint = EMPTY_OBJECT_FINGERPRINT,
            createdUnixMs = createdUnixMs,
            expiresUnixMs = createdUnixMs + 1_000_000,
        )
        return AndroidHostCommandRecord(
            ref = ref,
            canonicalPayload = "{}",
            phase = AndroidHostCommandPhase.Settled,
            state = AndroidHostCommandState.Committed,
            createdUnixMs = ref.createdUnixMs,
            updatedUnixMs = createdUnixMs + 100,
            terminalUnixMs = createdUnixMs + 100,
            resultJSON = "{}",
        )
    }

    private fun terminalHistoryEffect(
        commandRef: AndroidHostCommandRef,
        ordinal: Long,
        createdUnixMs: Long,
        index: Int,
    ): AndroidHostCommandEffect {
        val ready = AndroidHostCommandEffectPolicy.ready(
            effectID = "e1:${hex(index, 32)}",
            ordinal = ordinal,
            commandRef = commandRef,
            kind = AndroidHostCommandEffectKind.PublishNotification,
            nowUnixMs = createdUnixMs,
        )
        val claim = AndroidHostCommandEffectPolicy.claim(
            effect = ready,
            leaseOwner = "history-worker-$index",
            leaseUntilUnixMs = createdUnixMs + 10_000,
            nowUnixMs = createdUnixMs + 1,
        )
        return AndroidHostCommandEffectPolicy.settle(
            effect = claim.effect,
            proof = AndroidHostCommandEffectProof(
                proofID = "p1:${hex(index, 32)}",
                claim = claim.claim,
                outcome = AndroidHostCommandEffectProofOutcome.Succeeded,
                observedUnixMs = createdUnixMs + 2,
                externalWitnessID = "notification:history:$index",
            ),
            nowUnixMs = createdUnixMs + 2,
        ).effect
    }

    private fun pendingPermissionAuthority(
        artifacts: List<ArtifactFixture>,
    ): AndroidPlatformStateAuthority {
        require(artifacts.size == ARTIFACT_CAPACITY)
        val desired = artifacts.last()
        val lifecycle = AndroidTunnelArtifactLifecycle.prepareStart(
            AndroidTunnelArtifactLifecycle.restoreStopped(
                cursor = SESSION_CURSOR,
                retainedArtifacts = artifacts.dropLast(1)
                    .mapTo(linkedSetOf(), ArtifactFixture::descriptor),
            ),
            desired.descriptor,
        )
        val commandRef = AndroidHostCommandRef(
            logicalID = "m1:$COMMAND_CREATED:$COMMAND_EXPIRES:${"d".repeat(32)}",
            operation = AndroidHostCommandOperation.StartTunnel,
            payloadFingerprint = EMPTY_OBJECT_FINGERPRINT,
            createdUnixMs = COMMAND_CREATED,
            expiresUnixMs = COMMAND_EXPIRES,
        )
        val command = AndroidHostCommandRecord(
            ref = commandRef,
            canonicalPayload = "{}",
            phase = AndroidHostCommandPhase.WaitingExternal,
            state = AndroidHostCommandState.Running,
            createdUnixMs = COMMAND_CREATED,
            updatedUnixMs = COMMAND_CREATED,
            terminalUnixMs = null,
            targetSession = PENDING_CURSOR,
        )
        val permissionEffect = AndroidHostCommandEffectPolicy.ready(
            effectID = "e1:${"e".repeat(32)}",
            commandRef = commandRef,
            kind = AndroidHostCommandEffectKind.RequestVpnPermission,
            desiredSession = PENDING_CURSOR,
            desiredArtifact = desired.descriptor,
            nowUnixMs = COMMAND_CREATED,
        )
        return AndroidPlatformStateAuthority(
            host = AndroidHostDurableAggregate(
                version = AndroidHostStateVersion(HOST_LINEAGE, 1),
                commands = mapOf(commandRef.logicalID to command),
                effectHistories = mapOf(commandRef.logicalID to listOf(permissionEffect)),
                lifecycleOwnership = AndroidHostLifecycleOwnershipSnapshot(
                    AndroidHostLifecycleOwner(command, listOf(permissionEffect)),
                    null,
                ),
                artifactLifecycle = lifecycle,
                tunnelPhase = AndroidTunnelSessionPhase.PendingPermission,
                dedupeFloorUnixMs = 1,
            ),
            tunnelSession = AndroidTunnelSession(
                phase = AndroidTunnelSessionPhase.PendingPermission,
                ref = PENDING_CURSOR.ref,
                revision = PENDING_CURSOR.revision,
                config = String(desired.write.bytes()),
                configHash = desired.write.identity.sha256,
                profileID = "pending-profile",
                smartRouting = desired.descriptor.smartRouting,
                clashPort = 39_100,
                updatedAt = PENDING_CURSOR.updatedUnixMs,
                runtimeApply = AndroidRuntimeApplyOutcome.pending(
                    desired.descriptor.sourceStateVersion,
                ),
                configCoreStateVersion = desired.descriptor.sourceStateVersion,
            ),
            corruptTunnelSnapshot = null,
            preferences = AndroidPlatformPreferences("zh-CN", true, 1),
            permissionRequests = listOf(
                AndroidVpnPermissionRequestRegistration(
                    requestCode = AndroidHostVpnPermissionPolicy.FIRST_REQUEST_CODE,
                    ref = PENDING_CURSOR.ref,
                    resultGranted = null,
                    requestedAt = COMMAND_CREATED,
                ),
            ),
            dedupeFloorUnixMs = 1,
        )
    }

    private fun artifact(index: Int): ArtifactFixture {
        val bytes = "artifact-capacity-$index".toByteArray()
        val identity = AndroidTunnelArtifactContentIdentity(
            sha256 = sha256(bytes),
            sizeBytes = bytes.size.toLong(),
        )
        return ArtifactFixture(
            write = AndroidPlatformArtifactContentWrite(identity, bytes),
            descriptor = AndroidTunnelArtifactDescriptor(
                content = identity,
                provenance = AndroidTunnelArtifactProvenance(
                    sourceStateVersion = AndroidCoreStateVersion(
                        CORE_LINEAGE,
                        index.toLong() + 1,
                    ),
                    smartRouting = index % 2 == 0,
                ),
            ),
        )
    }

    private fun artifactCount(db: SQLiteDatabase): Long = db.rawQuery(
        "SELECT count(*) FROM tunnel_artifacts",
        null,
    ).use { cursor ->
        check(cursor.moveToFirst())
        cursor.getLong(0)
    }

    private fun tableCount(db: SQLiteDatabase, table: String): Long {
        require(Regex("[a-z_]+").matches(table))
        return db.rawQuery("SELECT count(*) FROM $table", null).use { cursor ->
            check(cursor.moveToFirst())
            cursor.getLong(0)
        }
    }

    private fun scalarLong(db: SQLiteDatabase, sql: String): Long = db.rawQuery(sql, null).use { cursor ->
        check(cursor.moveToFirst() && cursor.columnCount == 1)
        cursor.getLong(0)
    }

    private fun decodeAuthority(
        access: AndroidPlatformStateAuthoritySqliteDataAccess,
    ): AndroidPlatformStateAuthority = AndroidPlatformStateAuthoritySqlRowCodec.decode(
        requireNotNull(access.readRows()),
    )

    private fun failureMessages(error: Throwable): String = generateSequence(error) { it.cause }
        .mapNotNull(Throwable::message)
        .joinToString(" | ")

    private fun hex(value: Int, width: Int): String = value.toString(16).padStart(width, '0')

    private fun sha256(bytes: ByteArray): String = MessageDigest.getInstance("SHA-256")
        .digest(bytes)
        .joinToString("") { byte -> "%02x".format(byte.toInt() and 0xff) }

    private inline fun <Result> transaction(
        db: SQLiteDatabase,
        block: () -> Result,
    ): Result {
        db.beginTransaction()
        return try {
            block().also { db.setTransactionSuccessful() }
        } finally {
            db.endTransaction()
        }
    }

    private inline fun withDatabase(
        block: (SQLiteDatabase, AndroidPlatformStateAuthoritySqliteDataAccess) -> Unit,
    ) {
        val db = SQLiteDatabase.create(null)
        try {
            db.execSQL("PRAGMA foreign_keys = ON")
            val schema = AndroidPlatformStateSqliteSchema.readCanonicalSQL(context)
            AndroidPlatformStateSqliteSchema.create(db, schema)
            db.version = AndroidPlatformStateSqliteSchema.DATABASE_VERSION
            block(db, AndroidPlatformStateAuthoritySqliteDataAccess(db))
        } finally {
            db.close()
        }
    }

    private data class ArtifactFixture(
        val write: AndroidPlatformArtifactContentWrite,
        val descriptor: AndroidTunnelArtifactDescriptor,
    )

    private data class StartAdmissionFixture(
        val commandLogicalID: String,
        val expectedRows: AndroidPlatformStateAuthoritySqlRows,
        val candidateRows: AndroidPlatformStateAuthoritySqlRows,
        val admission: AndroidPlatformStateAppendAdmission,
    )

    private companion object {
        const val ARTIFACT_CAPACITY = 16
        const val HOST_LINEAGE = "h1:0123456789abcdef0123456789abcdef"
        const val CORE_LINEAGE = "s1:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
        const val COMMAND_CREATED = 1_735_689_600_100L
        const val COMMAND_EXPIRES = COMMAND_CREATED + 60_000L
        const val HISTORY_OLD_COMMAND_CREATED = COMMAND_CREATED + 100_000L
        const val HISTORY_OLD_EFFECT_CREATED = HISTORY_OLD_COMMAND_CREATED + 10L
        const val HISTORY_RETAINED_COMMAND_CREATED = HISTORY_OLD_COMMAND_CREATED + 1_000L
        const val HISTORY_RETAINED_EFFECT_CREATED = HISTORY_RETAINED_COMMAND_CREATED + 10L
        const val EMPTY_OBJECT_FINGERPRINT =
            "sha256:44136fa355b3678a1146ad16f7e8649e94fb4fc21fe77e8310c060f61caaff8a"
        val SESSION_CURSOR = AndroidTunnelSessionCursor(
            ref = AndroidTunnelSessionRef("b".repeat(64), 1),
            revision = 1,
            updatedUnixMs = 1_735_689_600_000L,
        )
        val PENDING_CURSOR = AndroidTunnelSessionCursor(
            ref = AndroidTunnelSessionRef("c".repeat(64), 2),
            revision = 1,
            updatedUnixMs = 1_735_689_600_001L,
        )
    }
}
