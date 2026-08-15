package app.netpilot.android

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertThrows
import org.junit.Test
import org.json.JSONObject

class NativeRuntimeProcessDeathWakeEvidencePolicyTest {
    @Test
    fun terminalFenceKeepsParkingAfterSpuriousReturns() {
        var parkCount = 0
        val failure = assertThrows(IllegalStateException::class.java) {
            NativeRuntimeProcessDeathTerminalFence.parkForever {
                parkCount += 1
                if (parkCount == 3) error("stop test")
            }
        }

        assertEquals("stop test", failure.message)
        assertEquals(3, parkCount)
    }

    @Test
    fun isolationPolicyLeavesExactlyOnePersistentWakePathPerMode() {
        assertEquals(
            NativeRuntimeProcessDeathIsolationPlan(
                workManagerIsolation =
                    NativeRuntimeProcessDeathWorkManagerIsolation.CancelAll,
                quiesceDeadlineWatchdog = true,
            ),
            NativeRuntimeProcessDeathIsolationPolicy.plan(
                NativeRuntimeProcessDeathWakeEvidenceMode.StickyAuthorityRecovery,
            ),
        )
        assertEquals(
            NativeRuntimeProcessDeathIsolationPlan(
                workManagerIsolation =
                    NativeRuntimeProcessDeathWorkManagerIsolation.PreserveRequiredPair,
                quiesceDeadlineWatchdog = true,
            ),
            NativeRuntimeProcessDeathIsolationPolicy.plan(
                NativeRuntimeProcessDeathWakeEvidenceMode.WorkManagerPersistent,
            ),
        )
        assertEquals(
            NativeRuntimeProcessDeathIsolationPlan(
                workManagerIsolation =
                    NativeRuntimeProcessDeathWorkManagerIsolation.CancelAll,
                quiesceDeadlineWatchdog = false,
            ),
            NativeRuntimeProcessDeathIsolationPolicy.plan(
                NativeRuntimeProcessDeathWakeEvidenceMode.DirectDeadlineIsolated,
            ),
        )
    }

    @Test
    fun stickyRecoverySelectionRequiresZeroFrameworkFlags() {
        listOf(0x1, 0x2, 0x3, 0x4, Int.MAX_VALUE).forEach { frameworkFlags ->
            assertNull(
                NativeRuntimeProcessDeathStickyRecoveryEvidencePolicy.selectVerifiedCallback(
                    values = listOf(
                        verifiedServiceStart(
                            frameworkFlags = frameworkFlags,
                            kind = AndroidVpnServiceVerifiedFrameworkStart.Kind.StickyRecovery,
                        ),
                    ),
                    expectedProcessID = 41,
                ),
            )
        }
        assertNull(
            NativeRuntimeProcessDeathStickyRecoveryEvidencePolicy.selectVerifiedCallback(
                values = listOf(
                    verifiedServiceStart(
                        frameworkFlags = 0,
                        kind = AndroidVpnServiceVerifiedFrameworkStart.Kind.StickyRecovery,
                        processID = 42,
                    ),
                    verifiedServiceStart(
                        frameworkFlags = 0,
                        kind = AndroidVpnServiceVerifiedFrameworkStart.Kind.DurableRecovery,
                    ),
                ),
                expectedProcessID = 41,
            ),
        )

        val expected = verifiedServiceStart(
            frameworkFlags = 0,
            kind = AndroidVpnServiceVerifiedFrameworkStart.Kind.StickyRecovery,
            ordinal = 9,
            recordedUnixMs = 900,
        )
        assertEquals(
            expected,
            NativeRuntimeProcessDeathStickyRecoveryEvidencePolicy.selectVerifiedCallback(
                values = listOf(
                    expected.copy(ordinal = 10, recordedUnixMs = 1_000),
                    expected,
                ),
                expectedProcessID = 41,
            ),
        )
    }

    @Test
    fun persistentRestartSeedCodecSelectsOnlyTheTwoExactFallbackModes() {
        listOf(
            "direct_deadline_isolated",
            "workmanager_persistent",
        ).forEach { wakeEvidenceMode ->
            val seed = NativeRuntimeProcessDeathPersistentRestartSeedCodec.decodeOrNull(
                """
                {
                  "schema_version": 1,
                  "scenario": "native_runtime_process_death",
                  "wake_evidence_mode": "$wakeEvidenceMode"
                }
                """.trimIndent(),
            )
            assertEquals(
                NativeRuntimeProcessDeathPersistentRestartSeed(
                    schemaVersion = 1,
                    scenario = "native_runtime_process_death",
                    wakeEvidenceMode = wakeEvidenceMode,
                ),
                seed,
            )
            assertEquals(true, seed?.selectsFallbackIsolation())
        }
        assertEquals(
            false,
            NativeRuntimeProcessDeathPersistentRestartSeedCodec.decodeOrNull(
                """
                {
                  "schema_version": 1,
                  "scenario": "native_runtime_process_death",
                  "wake_evidence_mode": "sticky_authority_recovery"
                }
                """.trimIndent(),
            )?.selectsFallbackIsolation(),
        )
        listOf(
            null,
            "",
            "{",
            """{"scenario":"native_runtime_process_death","wake_evidence_mode":"direct_deadline_isolated"}""",
            """{"schema_version":"1","scenario":"native_runtime_process_death","wake_evidence_mode":"direct_deadline_isolated"}""",
        ).forEach { content ->
            assertNull(
                NativeRuntimeProcessDeathPersistentRestartSeedCodec.decodeOrNull(content),
            )
        }
    }

    @Test
    fun fallbackInterceptorReadsPersistentSelectionOnEveryCallback() {
        var seed: NativeRuntimeProcessDeathPersistentRestartSeed? = null
        var seedReads = 0
        val records =
            mutableListOf<NativeRuntimeProcessDeathPersistentRestartSuppression>()
        val interceptor = NativeRuntimeProcessDeathPersistentRestartInterceptor(
            readSeed = {
                seedReads += 1
                seed
            },
            recordSuppression = records::add,
            processID = { 41 },
            wallClock = { 1_000 },
            elapsedRealtime = { 100 },
        )

        assertEquals(
            AndroidVpnServiceStartReturnMode.Sticky,
            interceptor.intercept(AndroidVpnServiceStartReturnMode.Sticky),
        )
        seed = NativeRuntimeProcessDeathPersistentRestartSeed(
            schemaVersion = 1,
            scenario = "native_runtime_process_death",
            wakeEvidenceMode = "direct_deadline_isolated",
        )
        assertEquals(
            AndroidVpnServiceStartReturnMode.NotSticky,
            interceptor.intercept(AndroidVpnServiceStartReturnMode.Sticky),
        )
        assertEquals(
            AndroidVpnServiceStartReturnMode.NotSticky,
            interceptor.intercept(AndroidVpnServiceStartReturnMode.NotSticky),
        )
        seed = checkNotNull(seed).copy(wakeEvidenceMode = "workmanager_persistent")
        assertEquals(
            AndroidVpnServiceStartReturnMode.NotSticky,
            interceptor.intercept(AndroidVpnServiceStartReturnMode.Sticky),
        )
        seed = checkNotNull(seed).copy(wakeEvidenceMode = "sticky_authority_recovery")
        assertEquals(
            AndroidVpnServiceStartReturnMode.Sticky,
            interceptor.intercept(AndroidVpnServiceStartReturnMode.Sticky),
        )
        seed = null
        assertEquals(
            AndroidVpnServiceStartReturnMode.Sticky,
            interceptor.intercept(AndroidVpnServiceStartReturnMode.Sticky),
        )

        assertEquals(6, seedReads)
        assertEquals(
            listOf(
                NativeRuntimeProcessDeathPersistentRestartSuppression(
                    seed = NativeRuntimeProcessDeathPersistentRestartSeed(
                        schemaVersion = 1,
                        scenario = "native_runtime_process_death",
                        wakeEvidenceMode = "direct_deadline_isolated",
                    ),
                    productionMode = AndroidVpnServiceStartReturnMode.Sticky,
                    selectedMode = AndroidVpnServiceStartReturnMode.NotSticky,
                    processID = 41,
                    recordedUnixMs = 1_000,
                    recordedElapsedRealtimeMs = 100,
                ),
                NativeRuntimeProcessDeathPersistentRestartSuppression(
                    seed = NativeRuntimeProcessDeathPersistentRestartSeed(
                        schemaVersion = 1,
                        scenario = "native_runtime_process_death",
                        wakeEvidenceMode = "workmanager_persistent",
                    ),
                    productionMode = AndroidVpnServiceStartReturnMode.Sticky,
                    selectedMode = AndroidVpnServiceStartReturnMode.NotSticky,
                    processID = 41,
                    recordedUnixMs = 1_000,
                    recordedElapsedRealtimeMs = 100,
                ),
            ),
            records,
        )
    }

    @Test
    fun primaryAndUnknownModesLeaveStickyAndNonStickySelectionsUnchanged() {
        val records =
            mutableListOf<NativeRuntimeProcessDeathPersistentRestartSuppression>()
        listOf("sticky_authority_recovery", "unknown").forEach { wakeEvidenceMode ->
            val interceptor = NativeRuntimeProcessDeathPersistentRestartInterceptor(
                readSeed = {
                    NativeRuntimeProcessDeathPersistentRestartSeed(
                        schemaVersion = 1,
                        scenario = "native_runtime_process_death",
                        wakeEvidenceMode = wakeEvidenceMode,
                    )
                },
                recordSuppression = records::add,
                processID = { 42 },
                wallClock = { 2_000 },
                elapsedRealtime = { 200 },
            )
            AndroidVpnServiceStartReturnMode.entries.forEach { productionMode ->
                assertEquals(productionMode, interceptor.intercept(productionMode))
            }
        }
        assertEquals(
            emptyList<NativeRuntimeProcessDeathPersistentRestartSuppression>(),
            records,
        )
    }

    @Test
    fun suppressionEvidenceFailureFallsBackToProductionSticky() {
        val interceptor = NativeRuntimeProcessDeathPersistentRestartInterceptor(
            readSeed = {
                NativeRuntimeProcessDeathPersistentRestartSeed(
                    schemaVersion = 1,
                    scenario = "native_runtime_process_death",
                    wakeEvidenceMode = "workmanager_persistent",
                )
            },
            recordSuppression = { error("cannot persist suppression evidence") },
            processID = { 43 },
            wallClock = { 3_000 },
            elapsedRealtime = { 300 },
        )
        val previous = AndroidVpnServiceStartReturnModeInterception.install(interceptor)
        try {
            assertEquals(
                AndroidVpnServiceStartReturnMode.Sticky,
                AndroidVpnServiceStartReturnModeInterception.select(
                    AndroidVpnServiceStartReturnMode.Sticky,
                ),
            )
        } finally {
            AndroidVpnServiceStartReturnModeInterception.install(previous)
        }
    }

    @Test
    fun suppressionEvidenceRequiresExactFallbackModeStickySelectionAndOldPid() {
        listOf(
            "direct_deadline_isolated",
            "workmanager_persistent",
        ).forEach { wakeEvidenceMode ->
            val selected =
                NativeRuntimeProcessDeathPersistentRestartSuppressionEvidencePolicy
                    .requireOldProcessSuppression(
                        evidence = persistentRestartSuppressionEvidence(
                            wakeEvidenceMode = wakeEvidenceMode,
                        ),
                        expectedOldPID = 41,
                        expectedWakeEvidenceMode = wakeEvidenceMode,
                    )
            assertEquals(wakeEvidenceMode, selected.getString("wake_evidence_mode"))
            assertEquals("sticky", selected.getString("production_mode"))
            assertEquals("not_sticky", selected.getString("selected_mode"))
        }

        assertThrows(IllegalStateException::class.java) {
            NativeRuntimeProcessDeathPersistentRestartSuppressionEvidencePolicy
                .requireOldProcessSuppression(
                    evidence = persistentRestartSuppressionEvidence(
                        wakeEvidenceMode = "direct_deadline_isolated",
                    ),
                    expectedOldPID = 41,
                    expectedWakeEvidenceMode = "workmanager_persistent",
                )
        }
        assertThrows(IllegalArgumentException::class.java) {
            NativeRuntimeProcessDeathPersistentRestartSuppressionEvidencePolicy
                .requireOldProcessSuppression(
                    evidence = persistentRestartSuppressionEvidence(
                        wakeEvidenceMode = "sticky_authority_recovery",
                    ),
                    expectedOldPID = 41,
                    expectedWakeEvidenceMode = "sticky_authority_recovery",
                )
        }
    }

    @Test
    fun directDeadlineModeRequiresDirectInvocationAndTerminalBeforeEveryWorker() {
        val checks = NativeRuntimeProcessDeathWakeEvidencePolicy.additionalChecks(
            mode = NativeRuntimeProcessDeathWakeEvidenceMode.DirectDeadlineIsolated,
            replacementWorkerInvoked = false,
            directDeadlineInvoked = true,
            verifiedStickyRecovery = false,
            stickyRecoveryPrecededTerminalReceipt = false,
            terminalReceiptUnixMs = 100,
            newProcessWorkerInvocationUnixMs = listOf(101, 120),
        )

        assertEquals(
            mapOf(
                "direct_deadline_invoked_in_new_pid" to true,
                "terminal_before_any_new_pid_worker_invocation" to true,
            ),
            checks,
        )
    }

    @Test
    fun directDeadlineModeRejectsWorkerAtOrBeforeTerminalReceipt() {
        val checks = NativeRuntimeProcessDeathWakeEvidencePolicy.additionalChecks(
            mode = NativeRuntimeProcessDeathWakeEvidenceMode.DirectDeadlineIsolated,
            replacementWorkerInvoked = true,
            directDeadlineInvoked = true,
            verifiedStickyRecovery = false,
            stickyRecoveryPrecededTerminalReceipt = false,
            terminalReceiptUnixMs = 100,
            newProcessWorkerInvocationUnixMs = listOf(99, 100, 101),
        )

        assertEquals(false, checks.getValue("terminal_before_any_new_pid_worker_invocation"))
    }

    @Test
    fun workManagerModeLeavesSystemJobWakeAttributionToTheHostGate() {
        val checks = NativeRuntimeProcessDeathWakeEvidencePolicy.additionalChecks(
            mode = NativeRuntimeProcessDeathWakeEvidenceMode.WorkManagerPersistent,
            replacementWorkerInvoked = false,
            directDeadlineInvoked = false,
            verifiedStickyRecovery = false,
            stickyRecoveryPrecededTerminalReceipt = false,
            terminalReceiptUnixMs = 100,
            newProcessWorkerInvocationUnixMs = emptyList(),
        )

        assertEquals(
            mapOf(
                "replacement_worker_invoked_in_new_pid" to false,
            ),
            checks,
        )
    }

    @Test
    fun stickyAuthorityModeRequiresVerifiedNonRedeliveredCallbackBeforeTerminalReceipt() {
        val checks = NativeRuntimeProcessDeathWakeEvidencePolicy.additionalChecks(
            mode = NativeRuntimeProcessDeathWakeEvidenceMode.StickyAuthorityRecovery,
            replacementWorkerInvoked = false,
            directDeadlineInvoked = false,
            verifiedStickyRecovery = true,
            stickyRecoveryPrecededTerminalReceipt = true,
            terminalReceiptUnixMs = 100,
            newProcessWorkerInvocationUnixMs = emptyList(),
        )

        assertEquals(
            mapOf(
                "verified_sticky_recovery_in_new_pid" to true,
                "sticky_recovery_preceded_terminal_receipt" to true,
            ),
            checks,
        )
    }

    @Test
    fun evidenceModeWireValuesAreExact() {
        assertEquals(
            NativeRuntimeProcessDeathWakeEvidenceMode.StickyAuthorityRecovery,
            NativeRuntimeProcessDeathWakeEvidenceMode.fromWireValue(
                "sticky_authority_recovery",
            ),
        )
        assertEquals(
            NativeRuntimeProcessDeathWakeEvidenceMode.WorkManagerPersistent,
            NativeRuntimeProcessDeathWakeEvidenceMode.fromWireValue(
                "workmanager_persistent",
            ),
        )
        assertEquals(
            NativeRuntimeProcessDeathWakeEvidenceMode.DirectDeadlineIsolated,
            NativeRuntimeProcessDeathWakeEvidenceMode.fromWireValue("direct_deadline_isolated"),
        )
        assertThrows(IllegalStateException::class.java) {
            NativeRuntimeProcessDeathWakeEvidenceMode.fromWireValue("direct")
        }
    }

    @Test
    fun forcedFreezeHandshakeRejectsQuiesceBeforeRepositoryFenceIsReady() {
        val handshake = NativeRuntimeProcessDeathForcedFreezeHandshake()

        assertThrows(IllegalStateException::class.java) {
            handshake.prepareQuiesceRequest(100, 10)
        }
    }

    @Test
    fun forcedFreezeHandshakeAcceptsOnlyOneQuiesceRequest() {
        val handshake = NativeRuntimeProcessDeathForcedFreezeHandshake()
        handshake.markReady()

        handshake.prepareQuiesceRequest(100, 10)

        assertThrows(IllegalStateException::class.java) {
            handshake.prepareQuiesceRequest(101, 11)
        }
    }

    @Test
    fun forcedFreezeHandshakeReturnsExactQuiesceTimestampsAfterReceiverRelease() {
        val handshake = NativeRuntimeProcessDeathForcedFreezeHandshake()
        handshake.markReady()
        val releaseAfterReceiverReturn = handshake.prepareQuiesceRequest(123_456, 4_321)

        releaseAfterReceiverReturn.run()

        assertEquals(
            NativeRuntimeProcessDeathHandshakeRequest(123_456, 4_321),
            handshake.awaitQuiesceRequest(100),
        )
    }

    @Test
    fun forcedFreezeHandshakeRejectsFreezeBeforeApplicationQuiesce() {
        val handshake = NativeRuntimeProcessDeathForcedFreezeHandshake()
        handshake.markReady()
        handshake.prepareQuiesceRequest(100, 10).run()
        handshake.awaitQuiesceRequest(100)

        assertThrows(IllegalStateException::class.java) {
            handshake.prepareFreezeRequest(101, 11)
        }
    }

    @Test
    fun forcedFreezeHandshakeReturnsExactFreezeTimestampsAfterQuiesce() {
        val handshake = NativeRuntimeProcessDeathForcedFreezeHandshake()
        handshake.markReady()
        handshake.prepareQuiesceRequest(100, 10).run()
        handshake.awaitQuiesceRequest(100)
        handshake.markQuiesced()
        val releaseAfterReceiverReturn = handshake.prepareFreezeRequest(123_456, 4_321)

        releaseAfterReceiverReturn.run()

        assertEquals(
            NativeRuntimeProcessDeathHandshakeRequest(123_456, 4_321),
            handshake.awaitFreezeRequest(100),
        )
    }

    @Test
    fun forcedFreezeHandshakeCancelMakesAwaitFailWithoutRelease() {
        val handshake = NativeRuntimeProcessDeathForcedFreezeHandshake()
        handshake.markReady()

        handshake.cancel()

        assertThrows(IllegalStateException::class.java) {
            handshake.awaitQuiesceRequest(100)
        }
        assertThrows(IllegalStateException::class.java) {
            handshake.prepareQuiesceRequest(100, 10)
        }
    }

    @Test
    fun pairIsolationSelectsOnlyAdditionalUnfinishedWorkForCancellation() {
        assertEquals(
            setOf("additional"),
            NativeRuntimeProcessDeathWorkManagerQuiescePolicy
                .unfinishedExtrasToCancel(
                    values = listOf(
                        NativeRuntimeProcessDeathWorkState("old", "succeeded", finished = true),
                        NativeRuntimeProcessDeathWorkState("exact", "running", finished = false),
                        NativeRuntimeProcessDeathWorkState(
                            "periodic",
                            "enqueued",
                            finished = false,
                        ),
                        NativeRuntimeProcessDeathWorkState(
                            "additional",
                            "enqueued",
                            finished = false,
                        ),
                    ),
                    exactUUID = "exact",
                    periodicUUID = "periodic",
                ),
        )

        assertThrows(IllegalStateException::class.java) {
            NativeRuntimeProcessDeathWorkManagerQuiescePolicy
                .unfinishedExtrasToCancel(
                    values = listOf(
                        NativeRuntimeProcessDeathWorkState(
                            "exact",
                            "running",
                            finished = false,
                        ),
                        NativeRuntimeProcessDeathWorkState(
                            "replacement",
                            "enqueued",
                            finished = false,
                        ),
                    ),
                    exactUUID = "exact",
                    periodicUUID = "periodic",
                )
        }
        assertThrows(IllegalStateException::class.java) {
            NativeRuntimeProcessDeathWorkManagerQuiescePolicy
                .unfinishedExtrasToCancel(
                    values = listOf(
                        NativeRuntimeProcessDeathWorkState(
                            "exact",
                            "cancelled",
                            finished = true,
                        ),
                        NativeRuntimeProcessDeathWorkState(
                            "periodic",
                            "enqueued",
                            finished = false,
                        ),
                    ),
                    exactUUID = "exact",
                    periodicUUID = "periodic",
                )
        }
    }

    @Test
    fun pairIsolationRequiresExactlyTheRecoveryPairAfterCancellation() {
        NativeRuntimeProcessDeathWorkManagerQuiescePolicy
            .requireUnfinishedSetEqualsRequiredPair(
                values = listOf(
                    NativeRuntimeProcessDeathWorkState("old", "succeeded", finished = true),
                    NativeRuntimeProcessDeathWorkState("extra", "cancelled", finished = true),
                    NativeRuntimeProcessDeathWorkState("exact", "running", finished = false),
                    NativeRuntimeProcessDeathWorkState("periodic", "enqueued", finished = false),
                ),
                exactUUID = "exact",
                periodicUUID = "periodic",
            )

        assertThrows(IllegalStateException::class.java) {
            NativeRuntimeProcessDeathWorkManagerQuiescePolicy
                .requireUnfinishedSetEqualsRequiredPair(
                    values = listOf(
                        NativeRuntimeProcessDeathWorkState("exact", "running", finished = false),
                        NativeRuntimeProcessDeathWorkState(
                            "periodic",
                            "enqueued",
                            finished = false,
                        ),
                        NativeRuntimeProcessDeathWorkState("extra", "enqueued", finished = false),
                    ),
                    exactUUID = "exact",
                    periodicUUID = "periodic",
                )
        }
    }

    @Test
    fun quiescePolicyRequiresEveryRecordedWorkCancelledAndNoTaggedUnfinishedWork() {
        NativeRuntimeProcessDeathWorkManagerQuiescePolicy.requireCancelledSet(
            values = listOf(
                NativeRuntimeProcessDeathWorkState("old", "succeeded", finished = true),
                NativeRuntimeProcessDeathWorkState("exact", "cancelled", finished = true),
                NativeRuntimeProcessDeathWorkState("periodic", "cancelled", finished = true),
            ),
            requiredUUIDs = setOf("exact", "periodic"),
        )

        assertThrows(IllegalStateException::class.java) {
            NativeRuntimeProcessDeathWorkManagerQuiescePolicy.requireCancelledSet(
                values = listOf(
                    NativeRuntimeProcessDeathWorkState("exact", "cancelled", finished = true),
                    NativeRuntimeProcessDeathWorkState("periodic", "enqueued", finished = false),
                ),
                requiredUUIDs = setOf("exact", "periodic"),
            )
        }
        assertThrows(IllegalStateException::class.java) {
            NativeRuntimeProcessDeathWorkManagerQuiescePolicy.requireCancelledSet(
                values = listOf(
                    NativeRuntimeProcessDeathWorkState("exact", "cancelled", finished = true),
                    NativeRuntimeProcessDeathWorkState("periodic", "cancelled", finished = true),
                ),
                requiredUUIDs = setOf("exact", "periodic", "additional"),
            )
        }
    }

    private fun persistentRestartSuppressionEvidence(
        wakeEvidenceMode: String,
    ): JSONObject = JSONObject()
        .put("schema_version", 1)
        .put("scenario", "native_runtime_process_death")
        .put("wake_evidence_mode", wakeEvidenceMode)
        .put("suppressed_callback_count", 2)
        .put("production_mode", "sticky")
        .put("selected_mode", "not_sticky")
        .put("pid", 41)
        .put("recorded_unix_ms", 1_000)
        .put("recorded_elapsed_realtime_ms", 100)

    private fun verifiedServiceStart(
        frameworkFlags: Int,
        kind: AndroidVpnServiceVerifiedFrameworkStart.Kind,
        processID: Int = 41,
        ordinal: Long = 1,
        recordedUnixMs: Long = 1_000,
    ): AndroidVpnServiceVerifiedFrameworkStart =
        AndroidVpnServiceVerifiedFrameworkStart(
            ordinal = ordinal,
            processID = processID,
            startID = 7,
            frameworkFlags = frameworkFlags,
            kind = kind,
            recordedUnixMs = recordedUnixMs,
            recordedElapsedRealtimeMs = 100,
        )
}
