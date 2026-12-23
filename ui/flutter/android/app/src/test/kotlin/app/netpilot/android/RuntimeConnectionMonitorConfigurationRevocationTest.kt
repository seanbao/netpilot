package app.netpilot.android

import app.netpilot.contract.v1.ErrorCode
import app.netpilot.contract.v1.ErrorOrigin
import app.netpilot.contract.v1.FieldViolation
import app.netpilot.contract.v1.MetricSample
import app.netpilot.contract.v1.RuntimeObservation
import app.netpilot.contract.v1.RuntimeDNSBufferSnapshot
import app.netpilot.contract.v1.RuntimeDNSBufferedEvent
import app.netpilot.contract.v1.RuntimeDNSReportScope
import app.netpilot.contract.v1.RuntimePathPlanSource
import app.netpilot.contract.v1.SelectGroupMember
import app.netpilot.contract.v1.SetSelectorGroupSelectionRequest
import org.json.JSONObject
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import java.util.Collections
import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicBoolean
import java.util.concurrent.atomic.AtomicInteger
import java.util.concurrent.atomic.AtomicReference

/**
 * Actual monitor + real telemetry owner/lane, with JVM fake Core/native ports.
 * Empty catalog snapshots exercise publication/revocation, not executable grants,
 * JNI, fixed-route socket behavior, or a device installation.
 */
class RuntimeConnectionMonitorConfigurationRevocationTest {
    @Test
    fun `reports while offline wait for the actual network and never spend the build retry budget`() {
        withRevocationFixture { f ->
            f.onBuild = { throw scopedControlBusy() }
            f.commit(2, 'c')
            f.refresh(2)
            f.awaitIdle()
            val stale = f.deadlines.retry()
            f.changeNetwork(null)
            f.onBuild = {}
            val before = f.builds.toList()
            stale.fireEvenIfCancelled()
            for (generation in 3L..12L) {
                f.commit(generation, 'c')
                f.monitor.writeConnectionSnapshots(listOf(custodyFlow("offline-$generation", ref = null)))
                f.awaitIdle()
            }
            f.refresh(12)
            f.awaitIdle()
            assertEquals(before, f.builds.toList())
            assertFalse(f.deadlines.hasRetry())
            assertEquals(0L, f.nativeGeneration())
            assertEquals(AndroidRoutePlanRefreshState.Idle, f.refreshState())
            assertEquals(0L, f.monitor.statusSnapshot().reportFailures)
            f.changeNetwork(CUSTODY_CELL)
            f.awaitInstalled(12)
            assertEquals(before + 12L, f.builds.toList())
            assertEquals(CUSTODY_CELL, f.nativeNetwork())
        }
    }

    @Test
    fun `retry can run while snapshot expiry and ordinary evidence wake are armed`() {
        val f = ConfigurationRevocationFixture(
            ordinaryBinding = true, ordinaryDNSApplied = false, deadlinePort = AndroidRoutePlanDeadlines,
        )
        try {
            f.onBuild = { snapshot ->
                if (snapshot.stateVersion.generation == 2L) f.commit(3, 'c')
            }
            f.commit(2, 'c')
            assertTrue(f.refresh(2))
            f.awaitInstalled(3)
            assertEquals(listOf(1L, 2L, 3L), f.builds.toList())
            assertEquals(0L, f.monitor.statusSnapshot().reportFailures)
        } finally {
            f.monitor.stop()
        }
    }

    @After
    fun resetHostLogger() = NetpilotLog.setLevel("error")

    @Test
    fun `live selector uses the bound monitor epoch and ignores already replayed commits`() {
        val calls = mutableListOf<String>()
        val f = ConfigurationRevocationFixture(
            policyEnabled = false,
            initialSelectorControlRevision = 2L,
            selectorControl = AndroidMihomoSelectorControl(applyLive = { epoch, _, member, _, _, close ->
                calls += "$epoch/$member/$close"
                "{}"
            }),
        )
        val bound = f.boundOwner.get()
        check(bound.isNotEmpty())
        val command = SetSelectorGroupSelectionRequest.newBuilder()
            .setProfileId(CUSTODY_PROFILE)
            .setCloseExistingConnections(true)
            .setSelect(SelectGroupMember.newBuilder().setGroupName("Gateway").setMemberName("DIRECT"))
        try {
            assertTrue(f.monitor.applySelectorGroupSelection(command.setExpectedControlRevision(1L).build()))
            assertTrue(calls.isEmpty())
            val current = command.setExpectedControlRevision(2L).build()
            assertTrue(f.monitor.applySelectorGroupSelection(current))
            assertTrue(f.monitor.applySelectorGroupSelection(current))
            assertEquals(listOf("$bound/DIRECT/true"), calls)
            assertTrue(f.monitor.active)
            assertEquals(bound, f.boundOwner.get())
        } finally {
            f.monitor.stop()
        }
        assertFalse(f.monitor.applySelectorGroupSelection(command.setExpectedControlRevision(3L).build()))
        assertEquals(1, calls.size)
    }

    @Test
    fun `standalone selector binds the canonical native artifact hash`() {
        val appliedOwner = AtomicReference("")
        val f = ConfigurationRevocationFixture(smartRouting = false, policyEnabled = false, routePlanPorts = false,
            selectorControl = AndroidMihomoSelectorControl(applyLive = { epoch, _, _, _, _, _ ->
                appliedOwner.set(epoch)
                "{}"
            }),
        )
        try {
            assertEquals("sha256:${"2".repeat(64)}", f.boundArtifactHash.get())
            assertTrue(f.boundOwner.get().isNotEmpty())
            assertTrue(f.monitor.applySelectorGroupSelection(selectorCommand(0, "Gateway", "DIRECT")))
            assertEquals(f.boundOwner.get(), appliedOwner.get())
            assertEquals(0, f.installCalls.get())
        } finally {
            f.monitor.stop()
        }
    }

    @Test
    fun `a deferred commit and a revision gap reconcile every saved selection and cleared group`() {
        val native = mutableMapOf("Cleared" to "old")
        val failOnce = AtomicBoolean(true)
        val f = ConfigurationRevocationFixture(policyEnabled = false, initialSelectorControlRevision = 1,
            initialOverriddenSelectorGroups = setOf("Cleared"),
            selectorControl = AndroidMihomoSelectorControl(applyLive = { _, group, member, reset, _, _ ->
                if (group == "Missed" && failOnce.compareAndSet(true, false)) error("temporary native failure")
                if (reset) native.remove(group) else native[group] = member
                "{}"
            }),
        )
        try {
            f.commit(2, 'c', enabled = false, selectorRevision = 2, overrides = mapOf("Cleared" to "old", "Missed" to "one"))
            assertFalse(f.monitor.applySelectorGroupSelection(selectorCommand(1, "Missed", "one")))
            assertEquals(mapOf("Cleared" to "old"), native)
            val saved = mapOf("Missed" to "one", "Other" to "two")
            f.commit(4, 'c', enabled = false, selectorRevision = 4, overrides = saved)
            assertTrue(f.monitor.applySelectorGroupSelection(selectorCommand(3, "Other", "two")))
            assertEquals(saved, native)
            // An old receipt cannot reapply a cleared choice or repeat its close sweep.
            assertTrue(f.monitor.applySelectorGroupSelection(selectorCommand(0, "Cleared", "old", close = true)))
            assertEquals(saved, native)
        } finally {
            f.monitor.stop()
        }
    }

    @Test
    fun `route plan publication reconciles a higher selector revision before building`() {
        val native = mutableMapOf("Cleared" to "old")
        val f = ConfigurationRevocationFixture(initialSelectorControlRevision = 1,
            initialOverriddenSelectorGroups = setOf("Cleared"),
            selectorControl = AndroidMihomoSelectorControl(applyLive = { _, group, member, reset, _, _ ->
                if (reset) native.remove(group) else native[group] = member
                "{}"
            }),
        )
        try {
            val saved = mapOf("New" to "member")
            f.onBuild = { snapshot ->
                assertEquals(3L, snapshot.selectorControlRevision)
                assertEquals(saved, native)
            }
            f.commit(2, 'c', selectorRevision = 3, overrides = saved)
            assertTrue(f.refresh(2))
            f.awaitInstalled(2)
            assertEquals(saved, native)
        } finally {
            f.monitor.stop()
        }
    }

    @Test
    fun `monitor stop does not wait for a selector socket close`() {
        val entered = CountDownLatch(1)
        val release = CountDownLatch(1)
        val stopped = CountDownLatch(1)
        val result = AtomicReference<Boolean>()
        val stopFailure = AtomicReference<Throwable>()
        val f = ConfigurationRevocationFixture(policyEnabled = false,
            selectorControl = AndroidMihomoSelectorControl(applyLive = { _, _, _, _, _, close ->
                check(close)
                entered.countDown()
                check(release.await(5, TimeUnit.SECONDS))
                "{}"
            }),
        )
        val apply = Thread { result.set(f.monitor.applySelectorGroupSelection(selectorCommand(0, "Gateway", "DIRECT", close = true))) }
        val stop = Thread {
            runCatching { f.monitor.stop() }.onFailure(stopFailure::set)
            stopped.countDown()
        }
        try {
            apply.start()
            assertTrue(entered.await(2, TimeUnit.SECONDS))
            stop.start()
            assertTrue(stopped.await(2, TimeUnit.SECONDS))
            assertEquals(null, stopFailure.get())
        } finally {
            release.countDown()
            apply.join(5_000)
            if (stop.state == Thread.State.NEW) f.monitor.stop() else stop.join(5_000)
        }
        assertEquals(false, result.get())
    }

    @Test
    fun `same underlay DNS capture recovery rebinds original ordinary source without a plan refresh`() {
        val f = ConfigurationRevocationFixture(smartRouting = false, ordinaryBinding = true)
        try {
            val before = requireNotNull(f.ordinaryDNS.source)
            assertEquals(before, f.ordinaryBoundCapture.get())
            f.dropOrdinaryCapture()
            f.wakeOrdinaryDNS()
            val restored = requireNotNull(f.ordinaryDNS.source)
            assertFalse(before.captureID == restored.captureID)
            assertEquals(before.copy(captureID = restored.captureID), restored)
            assertEquals("restored capture must own future ordinary rows", restored, f.ordinaryBoundCapture.get())
            val calls = f.ordinaryBindCalls.get()
            f.wakeOrdinaryDNS()
            assertEquals("unchanged successful capture must not rebind each wake", calls, f.ordinaryBindCalls.get())
            assertEquals(0L, f.monitor.statusSnapshot().probeRun)
        } finally { f.monitor.stop() }
    }

    @Test
    fun `a network lost just before subscription cannot leave startup evidence bound to Wi-Fi`() {
        val f = ConfigurationRevocationFixture(
            ordinaryBinding = true, routePlanPorts = false, loseNetworkAtSubscription = true,
        )
        try {
            assertEquals(0, f.ordinaryBindCalls.get())
            assertEquals(null, f.ordinaryDNS.source)
            f.changeOrdinaryNetwork(CUSTODY_WIFI)
            assertEquals(CUSTODY_WIFI, f.ordinaryBoundNetwork.get())
        } finally { f.monitor.stop() }
    }

    @Test
    fun `failed ordinary bind on a network callback allows same network retry`() {
        val f = ConfigurationRevocationFixture(smartRouting = false, ordinaryBinding = true)
        try {
            // Keep the independent scoped build unavailable so it cannot
            // incidentally repair the ordinary source under test.
            f.readFailure.set(true)
            f.ordinaryBindFailOnce.set(true)
            val next = CUSTODY_WIFI.copy(revision = CUSTODY_WIFI.revision + 1,
                dnsEpoch = CUSTODY_WIFI.dnsEpoch + 1, routeEpoch = CUSTODY_WIFI.routeEpoch + 1)
            f.changeOrdinaryNetwork(next)
            f.awaitIdle()
            assertEquals(null, f.ordinaryBoundCapture.get())
            val failedCalls = f.ordinaryBindCalls.get()
            f.networkChanges.currentCallback()()
            f.awaitIdle()
            assertEquals(failedCalls + 1, f.ordinaryBindCalls.get())
            assertEquals(next, f.ordinaryBoundNetwork.get())
            assertEquals(requireNotNull(f.ordinaryDNS.source), f.ordinaryBoundCapture.get())
            assertTrue(f.monitor.active)
            assertEquals(0L, f.monitor.statusSnapshot().probeRun)
        } finally { f.monitor.stop() }
    }

    @Test
    fun `same capture failed explicit ordinary rebind is retried on the DNS wake`() {
        val f = ConfigurationRevocationFixture(smartRouting = false, ordinaryBinding = true)
        try {
            val before = requireNotNull(f.ordinaryDNS.source)
            assertEquals(before, f.ordinaryBoundCapture.get())
            val initialCalls = f.ordinaryBindCalls.get()
            f.ordinaryBindFailOnce.set(true)
            f.commit(2, 'c') // Same configuration/owner/underlay/capture; new control snapshot only.
            assertTrue(f.refresh(2))
            f.awaitInstalled(2)
            assertEquals(before, f.ordinaryDNS.source)
            assertEquals(initialCalls + 1, f.ordinaryBindCalls.get())
            assertEquals(null, f.ordinaryBoundCapture.get())
            val failedCalls = f.ordinaryBindCalls.get()
            val builds = f.builds.toList()
            f.wakeOrdinaryDNS()
            assertEquals("failed explicit bind must invalidate the successful-capture cache", failedCalls + 1, f.ordinaryBindCalls.get())
            assertEquals(before, f.ordinaryDNS.source)
            assertEquals(before, f.ordinaryBoundCapture.get())
            assertEquals(builds, f.builds.toList()) // No scoped refresh incidentally repairs this binding.
            f.wakeOrdinaryDNS()
            assertEquals(failedCalls + 1, f.ordinaryBindCalls.get())
            assertEquals(0L, f.monitor.statusSnapshot().probeRun)
        } finally { f.monitor.stop() }
    }

    @Test
    fun `canonical policy disabled starts idle and network return cannot build a catalog`() {
        val f = ConfigurationRevocationFixture(policyEnabled = false)
        try {
            // An explicit acknowledged read prevents default Idle/empty fields
            // from satisfying this test before disabled-source handling ran.
            assertTrue(f.refresh(1))
            f.awaitIdle()
            assertTrue(f.sourceReads.get() > 0)
            assertEquals(emptyList<Long>(), f.builds.toList())
            assertEquals(0L, f.nativeGeneration())
            assertEquals(AndroidRoutePlanRefreshState.Idle, f.refreshState())
            assertEquals(0L, f.monitor.statusSnapshot().reportFailures)
            assertFalse(f.deadlines.hasRetry())
            f.changeNetwork(null)
            f.changeNetwork(CUSTODY_WIFI.copy(revision = 2, dnsEpoch = 2, routeEpoch = 2))
            f.awaitIdle()
            assertEquals(emptyList<Long>(), f.builds.toList())
            assertEquals(0L, f.nativeGeneration())
            assertEquals(AndroidRoutePlanRefreshState.Idle, f.refreshState())
            assertEquals(0L, f.monitor.statusSnapshot().reportFailures)
            assertFalse(f.deadlines.hasRetry())
        } finally { f.monitor.stop() }
    }

    @Test
    fun `canonical policy disable revokes old deadline and reenable reads a new source`() {
        val f = ConfigurationRevocationFixture(smartRouting = false)
        try {
            val oldDeadline = f.deadlines.expiry()
            f.commit(2, 'd', enabled = false)
            assertTrue(f.refresh(2))
            f.awaitIdle()
            assertEquals(0L, f.nativeGeneration())
            assertEquals(AndroidRoutePlanRefreshState.Idle, f.refreshState())
            oldDeadline.fireEvenIfCancelled()
            f.awaitIdle()
            assertEquals(listOf(1L), f.builds.toList())
            assertFalse(f.deadlines.hasRetry())
            assertEquals(0L, f.monitor.statusSnapshot().reportFailures)
            f.commit(3, 'e')
            assertTrue(f.refresh(3))
            f.awaitInstalled(3)
            assertEquals(listOf(1L, 3L), f.builds.toList())
            f.commit(4, 'f', enabled = false)
            assertTrue(f.refresh(4))
            f.awaitIdle()
            assertEquals(0L, f.nativeGeneration())
            assertEquals(AndroidRoutePlanRefreshState.Idle, f.refreshState())
            assertEquals(listOf(1L, 3L), f.builds.toList())
        } finally { f.monitor.stop() }
    }

    @Test
    fun `canonical policy disable retains a real revocation failure until clear succeeds`() {
        val f = ConfigurationRevocationFixture()
        try {
            f.clearFailure.set(true)
            f.commit(2, 'd', enabled = false)
            assertFalse(f.refresh(2))
            assertEquals(AndroidRoutePlanRefreshState.Failed, f.refreshState())
            assertTrue(f.ownerClearCalls.get() > 0)
            assertTrue(f.monitor.statusSnapshot().reportFailures > 0)
            assertEquals(listOf(1L), f.builds.toList())
            f.clearFailure.set(false)
            assertTrue(f.refresh(2))
            f.awaitIdle()
            assertEquals(0L, f.nativeGeneration())
            assertEquals(AndroidRoutePlanRefreshState.Idle, f.refreshState())
            assertFalse(f.deadlines.hasRetry())
            assertEquals(listOf(1L), f.builds.toList())
        } finally { f.monitor.stop() }
    }

    @Test
    fun `global smart routing off still maintains exact owner control snapshots without probes`() {
        val f = ConfigurationRevocationFixture(smartRouting = false)
        try {
            assertEquals(listOf(1L), f.builds.toList())
            assertEquals(0, f.monitor.statusSnapshot().adaptiveRoutePlan?.planCount)
            assertTrue(f.monitor.statusSnapshot().adaptiveRoutePlan?.defaultEntryAbsent == true)
            assertEquals(0L, f.monitor.statusSnapshot().probeRun)
            f.commit(2, 'c') // Metadata-only committed source movement: no native YAML rewrite.
            assertTrue(f.refresh(2))
            f.awaitInstalled(2)
            assertEquals(listOf(1L, 2L), f.builds.toList())
            assertEquals(0L, f.monitor.statusSnapshot().probeRun)
        } finally { f.monitor.stop() }
    }

    @Test
    fun `network loss clears before queued work and recovery reads only fresh source`() {
        val f = ConfigurationRevocationFixture(smartRouting = false)
        try {
            val oldDeadline = f.deadlines.expiry()
            f.changeNetwork(null)
            assertEquals(0L, f.nativeGeneration())
            assertEquals(AndroidRoutePlanRefreshState.Idle, f.refreshState())
            val builds = f.builds.size
            oldDeadline.fireEvenIfCancelled()
            f.awaitIdle()
            assertEquals(builds, f.builds.size)
            f.commit(2, 'c')
            f.changeNetwork(CUSTODY_WIFI.copy(revision = 2, dnsEpoch = 2, routeEpoch = 2))
            f.awaitInstalled(2)
            assertEquals(2L, f.nativeNetwork()?.dnsEpoch)
            assertEquals(listOf(1L, 2L), f.builds.toList())
        } finally { f.monitor.stop() }
    }

    @Test
    fun `network recovery read failure keeps no cached execution and bounded retry uses latest source`() {
        val f = ConfigurationRevocationFixture()
        try {
            f.changeNetwork(null)
            f.readFailure.set(true)
            f.changeNetwork(CUSTODY_WIFI.copy(revision = 2, dnsEpoch = 2, routeEpoch = 2))
            f.awaitIdle()
            assertEquals(0L, f.nativeGeneration())
            assertEquals(listOf(1L), f.builds.toList())
            assertEquals(AndroidRoutePlanRefreshState.Failed, f.refreshState())
            awaitConfigurationCondition { f.deadlines.hasRetry() }
            f.readFailure.set(false)
            f.commit(2, 'c')
            f.deadlines.retry().fireEvenIfCancelled()
            f.awaitInstalled(2)
            assertEquals(2L, f.nativeNetwork()?.dnsEpoch)
        } finally { f.monitor.stop() }
    }

    @Test
    fun `network queued epoch is discarded and stopped listener cannot publish`() {
        val f = ConfigurationRevocationFixture()
        try {
            val release = f.blockEventLane()
            f.changeNetwork(CUSTODY_WIFI.copy(revision = 2, dnsEpoch = 2, routeEpoch = 2))
            assertEquals(0L, f.nativeGeneration())
            f.changeNetwork(CUSTODY_WIFI.copy(revision = 3, dnsEpoch = 3, routeEpoch = 3))
            f.commit(2, 'c')
            release.countDown()
            f.awaitIdle()
            if (f.nativeGeneration() == 0L) f.deadlines.retry().fireEvenIfCancelled()
            f.awaitInstalled(2)
            assertEquals(3L, f.nativeNetwork()?.dnsEpoch)
            assertEquals(listOf(1L, 2L), f.builds.toList())
            val callback = f.networkChanges.currentCallback()
            f.monitor.stop()
            val builds = f.builds.size
            val clears = f.clearCalls.get()
            callback()
            assertEquals(builds, f.builds.size)
            assertEquals(clears, f.clearCalls.get())
            assertEquals(0, f.networkChanges.activeSubscriptions.get())
        } finally { f.monitor.stop() }
    }

    @Test
    fun `delayed old caller cannot replace a newer retry after its external epoch check`() {
        val deadlines = ConfigurationRevocationDeadlines()
        val currentEpoch = AtomicInteger(1)
        val wakes = mutableListOf<Int>()
        val exhausted = AtomicInteger(0)
        val retry = AndroidRoutePlanSnapshotRetry<Int>(deadlines, wakes::add, { exhausted.incrementAndGet() })
        retry.request(1) { currentEpoch.get() == 1 }
        val oldTimer = deadlines.retry()
        val externalCheckPassed = CountDownLatch(1)
        val releaseOldCaller = CountDownLatch(1)
        val oldCallerFailure = AtomicReference<Throwable?>()
        val oldCaller = Thread {
            try {
                // This check really passes before revocation. It is intentionally
                // insufficient: only the predicate under the retry lock may mutate it.
                assertEquals(1, currentEpoch.get())
                externalCheckPassed.countDown()
                assertTrue(releaseOldCaller.await(5, TimeUnit.SECONDS))
                retry.request(1) { currentEpoch.get() == 1 }
            } catch (error: Throwable) { oldCallerFailure.set(error) }
        }
        oldCaller.start()
        try {
            assertTrue(externalCheckPassed.await(5, TimeUnit.SECONDS))
            currentEpoch.set(2)
            retry.cancel()
            retry.request(2) { currentEpoch.get() == 2 }
            val newTimer = deadlines.retry()
            assertFalse(oldTimer.pending)
            releaseOldCaller.countDown()
            oldCaller.join(5_000L)
            assertFalse(oldCaller.isAlive)
            assertEquals(null, oldCallerFailure.get())
            assertEquals(2, deadlines.tasks.size)
            assertTrue(newTimer.pending)
            assertEquals(1, deadlines.pendingCount)
            oldTimer.fireEvenIfCancelled()
            assertTrue(wakes.isEmpty())
            assertTrue(newTimer.pending)
            newTimer.fireEvenIfCancelled()
            assertEquals(listOf(2), wakes)
            assertEquals(0, exhausted.get())
            assertEquals(0, deadlines.pendingCount)
        } finally {
            releaseOldCaller.countDown()
            oldCaller.join(5_000L)
            retry.close()
        }
    }

    @Test
    fun `configuration change revokes old publication before a failing build and retries from fresh Core`() {
        withRevocationFixture { f ->
            val oldDeadline = f.deadlines.expiry()
            f.commit(2, 'd')
            f.onBuild = { source ->
                assertEquals(0L, f.nativeGeneration())
                if (source.stateVersion.generation == 2L) error("OP141 build unavailable")
            }
            assertTrue(f.refresh(2))
            f.awaitIdle()
            assertEquals(0L, f.nativeGeneration())
            assertEquals(1, f.installCalls.get())
            assertEquals(AndroidRoutePlanRefreshState.Failed, f.refreshState())
            val builds = f.builds.size
            oldDeadline.fireEvenIfCancelled()
            f.awaitIdle()
            assertEquals(builds, f.builds.size)
            f.commit(3, 'd') // evidence-only movement in the already-authorized revision
            f.onBuild = {}
            f.deadlines.retry().fireEvenIfCancelled()
            f.awaitInstalled(3)
            assertEquals(listOf(1L, 2L, 3L), f.builds.toList())
            assertEquals(2, f.installCalls.get())
        }
    }

    @Test
    fun `native install failure cannot retain the pre-edit publication`() {
        withRevocationFixture { f ->
            f.commit(2, 'd')
            f.installFailure.set(true)
            assertTrue(f.refresh(2))
            f.awaitIdle()
            assertEquals(0L, f.nativeGeneration())
            assertEquals(AndroidRoutePlanRefreshState.Failed, f.refreshState())
            assertEquals(2, f.installCalls.get())
            f.installFailure.set(false)
            assertTrue(f.refresh(2))
            f.awaitInstalled(2)
        }
    }

    @Test
    fun `partial native publication with invalid receipt is cleared before recovery`() {
        withRevocationFixture { f ->
            f.commit(2, 'd')
            f.invalidInstallReceipt.set(true)
            assertTrue(f.refresh(2))
            f.awaitIdle()
            assertEquals(0L, f.nativeGeneration())
            assertFalse(f.refreshState() == AndroidRoutePlanRefreshState.Ready)
            assertTrue(f.clearCalls.get() >= 2)
            f.invalidInstallReceipt.set(false)
            f.deadlines.retry().fireEvenIfCancelled()
            f.awaitInstalled(2)
        }
    }

    @Test
    fun `repeated partial publication failures keep one six-delay retry budget across revoked epochs`() {
        withRevocationFixture { f ->
            f.commit(2, 'd')
            f.invalidInstallReceipt.set(true)
            assertTrue(f.refresh(2))
            f.awaitIdle()
            val observedDelays = mutableListOf<Long>()
            repeat(AndroidRoutePlanSnapshotRetry.MAX_ATTEMPTS) {
                val retry = f.deadlines.retry()
                observedDelays += retry.delayMs
                retry.fireEvenIfCancelled()
                f.awaitIdle()
                assertEquals(0L, f.nativeGeneration())
            }
            assertEquals(listOf(250L, 500L, 1_000L, 2_000L, 4_000L, 8_000L), observedDelays)
            assertEquals(2 + AndroidRoutePlanSnapshotRetry.MAX_ATTEMPTS, f.installCalls.get())
            assertEquals(0, f.deadlines.pendingCount)
            assertEquals(AndroidRoutePlanRefreshState.Failed, f.refreshState())
            val builds = f.builds.toList()
            f.deadlines.tasks.toList().forEach { it.fireEvenIfCancelled() }
            f.awaitIdle()
            assertEquals(builds, f.builds.toList())
            assertEquals(0, f.deadlines.pendingCount)
        }
    }

    @Test
    fun `committed refresh Core read failure never inherits diagnostic cache authority`() {
        withRevocationFixture { f ->
            f.commit(2, 'd')
            f.readFailure.set(true)
            assertFalse(f.refresh(2))
            assertEquals(0L, f.nativeGeneration())
            assertEquals(listOf(1L), f.builds.toList())
            assertEquals(AndroidRoutePlanRefreshState.Failed, f.refreshState())
            f.readFailure.set(false)
            assertTrue(f.refresh(2))
            f.awaitInstalled(2)
        }
    }

    @Test
    fun `Core source below committed minimum is revoked and never built`() {
        withRevocationFixture { f ->
            assertFalse(f.refresh(2)) // provider still returns v1, which the cache also holds
            assertEquals(0L, f.nativeGeneration())
            assertEquals(listOf(1L), f.builds.toList())
            assertEquals(AndroidRoutePlanRefreshState.Failed, f.refreshState())
            f.commit(2, 'd')
            assertTrue(f.refresh(2))
            f.awaitInstalled(2)
        }
    }

    @Test
    fun `throwing native clear retains required failure and blocks every new install until verified recovery`() {
        withRevocationFixture { f ->
            f.commit(2, 'd')
            f.clearFailure.set(true)
            assertFalse(f.refresh(2))
            assertEquals(1, f.installCalls.get())
            assertEquals(AndroidRoutePlanRefreshState.Failed, f.refreshState())
            assertTrue(f.ownerClearCalls.get() > 0)
            assertEquals("", f.boundOwner.get()) // fallback revokes owner, not native YAML/streams
            assertFalse(f.refresh(2))
            assertEquals(1, f.installCalls.get())
            f.clearFailure.set(false)
            assertTrue(f.refresh(2))
            f.awaitInstalled(2)
        }
    }

    @Test
    fun `clear returning while native status stays installed cannot report Ready or build new authority`() {
        withRevocationFixture { f ->
            f.commit(2, 'd')
            f.clearNoOp.set(true)
            assertFalse(f.refresh(2))
            assertEquals(1L, f.nativeGeneration())
            assertEquals(listOf(1L), f.builds.toList())
            assertEquals(AndroidRoutePlanRefreshState.Failed, f.refreshState())
            assertTrue(f.ownerClearCalls.get() > 0)
            f.clearNoOp.set(false)
            assertTrue(f.refresh(2))
            f.awaitInstalled(2)
        }
    }

    @Test
    fun `unparseable clear status is not trustworthy success`() {
        withRevocationFixture { f ->
            f.commit(2, 'd')
            f.invalidStatus.set(true)
            assertFalse(f.refresh(2))
            assertEquals(1, f.installCalls.get())
            assertEquals(AndroidRoutePlanRefreshState.Failed, f.refreshState())
            f.invalidStatus.set(false)
            assertTrue(f.refresh(2))
            f.awaitInstalled(2)
        }
    }

    @Test
    fun `same revision evidence-only state movement does not revoke existing publication`() {
        withRevocationFixture { f ->
            f.commit(2, 'c')
            assertTrue(f.refresh(2))
            f.awaitInstalled(2)
            assertEquals(0, f.clearCalls.get())
            assertEquals(0, f.ownerClearCalls.get())
            assertEquals(listOf(1L, 2L), f.builds.toList())
        }
    }

    @Test
    fun `withdrawn catalog schedules a fresh read before installation`() {
        withRevocationFixture { f ->
            f.commit(2, 'c')
            f.onBuild = {
                throw AndroidDefinitiveHostInternalCoreException(
                    ErrorCode.ERROR_CODE_UNAVAILABLE, ErrorOrigin.ERROR_ORIGIN_CORE,
                    "catalog changed", true,
                    listOf(FieldViolation.newBuilder().setField("build_route_plan_snapshot.catalog_reference").build()),
                )
            }
            assertTrue(f.refresh(2))
            f.awaitIdle()
            assertEquals(1, f.installCalls.get())
            assertEquals(1L, f.nativeGeneration())
            val retry = f.deadlines.retry()
            assertEquals(250L, retry.delayMs)
            f.commit(3, 'c')
            f.onBuild = {}
            retry.fireEvenIfCancelled()
            f.awaitInstalled(3)
            assertEquals(listOf(1L, 2L, 3L), f.builds.toList())
            assertEquals(2, f.installCalls.get())
            assertFalse(f.deadlines.hasRetry())
            assertEquals(0L, f.monitor.statusSnapshot().reportFailures)
            assertEquals(0, f.loggedErrors.get())
        }
    }

    @Test
    fun `pending native receipt defers OP133 retries without connection processing failures`() {
        withRevocationFixture { f ->
            f.commit(2, 'c')
            f.onBuild = {
                throw AndroidDefinitiveHostInternalCoreException(
                    ErrorCode.ERROR_CODE_UNAVAILABLE, ErrorOrigin.ERROR_ORIGIN_CORE,
                    "Native observations are awaiting acknowledgement", true,
                    listOf(FieldViolation.newBuilder().setField("build_route_plan_snapshot.scoped_observations").build()),
                )
            }
            assertTrue(f.refresh(2))
            f.awaitIdle()
            for (delay in listOf(250L, 500L)) {
                val retry = f.deadlines.retry()
                assertEquals(delay, retry.delayMs)
                retry.fireEvenIfCancelled()
                f.awaitIdle()
            }
            assertEquals(listOf(1L, 2L, 2L, 2L), f.builds.toList())
            assertEquals(1, f.installCalls.get())
            assertEquals(1L, f.nativeGeneration())
            assertEquals(0, f.clearCalls.get())
            // Preflush now persists the ACK within this OP133. Its incoming CAS is stale.
            f.onBuild = {
                f.commit(3, 'c')
                throw AndroidDefinitiveHostInternalCoreException(
                    ErrorCode.ERROR_CODE_CONFLICT, ErrorOrigin.ERROR_ORIGIN_CORE, "Core state changed", false,
                    listOf(FieldViolation.newBuilder().setField("build_route_plan_snapshot.context.expected_state_version").build()),
                )
            }
            f.deadlines.retry().fireEvenIfCancelled()
            f.awaitIdle()
            assertEquals(1, f.installCalls.get())
            f.onBuild = {}
            f.deadlines.retry().fireEvenIfCancelled()
            f.awaitInstalled(3)
            assertEquals(2, f.installCalls.get())
            assertEquals(AndroidRoutePlanRefreshState.Ready, f.refreshState())
            assertFalse(f.deadlines.hasRetry())
            assertEquals(0L, f.monitor.statusSnapshot().reportFailures)
            assertEquals(0, f.loggedErrors.get())
        }
    }

    @Test
    fun `unavailable committed authority is still reported without publishing`() {
        withRevocationFixture { f ->
            f.commit(2, 'c')
            f.onBuild = {
                throw AndroidDefinitiveHostInternalCoreException(
                    ErrorCode.ERROR_CODE_INTERNAL, ErrorOrigin.ERROR_ORIGIN_CORE,
                    "scoped enhancement: current committed native execution is unavailable", false, emptyList(),
                )
            }
            assertTrue(f.refresh(2))
            f.awaitIdle()
            // The telemetry slot is freed before the terminal callback
            // publishes its diagnostic. Observe both before checking exact counts.
            awaitConfigurationCondition {
                f.loggedErrors.get() > 0 && f.monitor.statusSnapshot().reportFailures > 0L
            }
            assertEquals(1, f.installCalls.get())
            assertEquals(1L, f.nativeGeneration())
            assertEquals(AndroidRoutePlanRefreshState.Failed, f.refreshState())
            assertEquals(1, f.loggedErrors.get())
            assertEquals(1L, f.monitor.statusSnapshot().reportFailures)
        }
    }

    @Test
    fun `typed scoped contention defers publication and retries only from current state`() {
        withRevocationFixture { f ->
            f.commit(2, 'c')
            f.onBuild = { throw scopedControlBusy() }
            assertTrue(f.refresh(2))
            f.awaitIdle()
            awaitConfigurationCondition { f.deadlines.hasRetry() }
            val retry = f.deadlines.retry()
            assertEquals(250L, retry.delayMs)
            assertEquals(0L, f.monitor.statusSnapshot().reportFailures)
            assertEquals(1L, f.nativeGeneration())
            assertEquals(0, f.clearCalls.get())
            f.onBuild = {}
            f.commit(3, 'c')
            retry.fireEvenIfCancelled()
            f.awaitInstalled(3)
            assertEquals(listOf(1L, 2L, 3L), f.builds.toList())
            assertEquals(0L, f.monitor.statusSnapshot().reportFailures)
            assertFalse(f.deadlines.hasRetry())
        }
    }

    @Test
    fun `scoped control busy on connection close retries only the plan without replaying the observation`() {
        withRevocationFixture { f ->
            f.commit(2, 'c')
            f.onBuild = { throw scopedControlBusy() }
            val closed = custodyFlow(ref = null).copy(
                state = "closed", closed = true, createdAt = 500L, closedAt = 1_000L, download = 2_048L,
            )
            f.monitor.writeConnectionSnapshots(listOf(closed))
            f.awaitIdle()
            awaitConfigurationCondition { f.deadlines.hasRetry() }
            val observed = f.monitor.statusSnapshot()
            assertEquals(observed.lastError, 0L, observed.reportFailures)
            assertEquals(1L, observed.observationsReported)
            assertEquals(0L, observed.pendingEventBatches)
            assertEquals(0L, observed.droppedEventBatches)
            assertEquals(1L, f.nativeGeneration())
            f.commit(3, 'c')
            f.onBuild = {}
            f.deadlines.retry().fireEvenIfCancelled()
            f.awaitInstalled(3)
            assertEquals(listOf(1L, 2L, 3L), f.builds.toList())
            assertEquals(1L, f.monitor.statusSnapshot().observationsReported)
            assertEquals(0L, f.monitor.statusSnapshot().reportFailures)
            assertEquals(0, f.clearCalls.get())
        }
    }

    @Test
    fun `setup review rebuilds a short holder once while the previous evidence is still current`() {
        withRevocationFixture { f ->
            f.scopeReviewAt = 5_450L
            assertTrue(f.refresh(1))
            val before = requireNotNull(f.monitor.currentPresentation())
            assertEquals(11_000L, before.validUntil)
            val wake = f.deadlines.tasks.single { it.pending }
            assertEquals(4_450L, wake.delayMs)
            f.now = 5_450L
            f.onBuild = {
                assertTrue(before === f.monitor.currentPresentation())
                f.validUntil = 35_450L
                f.scopeReviewAt = 29_900L
            }
            wake.fireEvenIfCancelled()
            f.awaitIdle()
            assertEquals(listOf(1L, 1L), f.builds.toList())
            assertEquals(2, f.installCalls.get())
            assertEquals(35_450L, f.monitor.currentPresentation()?.validUntil)
            assertEquals(24_450L, f.deadlines.tasks.single { it.pending }.delayMs)
            wake.fireEvenIfCancelled()
            f.awaitIdle()
            assertEquals(2, f.installCalls.get())
        }
    }

    @Test
    fun `successful native renewal moves the setup review without another Core build`() {
        withRevocationFixture { f ->
            f.scopeReviewAt = 5_450L
            assertTrue(f.refresh(1))
            val wake = f.deadlines.tasks.single { it.pending }
            f.now = 5_450L
            f.validUntil = 30_000L
            f.scopeReviewAt = 24_450L
            wake.fireEvenIfCancelled()
            f.awaitIdle()
            assertEquals(1, f.installCalls.get())
            assertEquals(listOf(1L), f.builds.toList())
            assertEquals(f.validUntil, f.monitor.currentPresentation()?.validUntil)
            assertEquals(19_000L, f.deadlines.tasks.single { it.pending }.delayMs)
        }
    }

    @Test
    fun `an unchanged review deadline cannot repeatedly trigger rebuilds`() {
        withRevocationFixture { f ->
            f.scopeReviewAt = 5_450L
            assertTrue(f.refresh(1))
            val wake = f.deadlines.tasks.single { it.pending }
            f.now = 5_450L
            wake.fireEvenIfCancelled()
            f.awaitIdle()
            assertEquals(2, f.installCalls.get())
            val expiry = f.deadlines.tasks.single { it.pending }
            assertEquals(5_550L, expiry.delayMs)
            assertTrue(f.refresh(1))
            assertTrue(expiry.pending)
            assertEquals(2, f.installCalls.get())
        }
    }

    @Test
    fun `expiry follows a verified native maintenance deadline without reinstalling the same plan`() {
        withRevocationFixture { f ->
            val first = requireNotNull(f.monitor.currentPresentation())
            val wake = f.deadlines.expiry()
            f.now = first.validUntil
            f.validUntil = f.now + 24_000L
            wake.fireEvenIfCancelled()
            f.awaitIdle()
            val renewed = requireNotNull(f.monitor.currentPresentation())
            assertEquals(first.expectation, renewed.expectation)
            assertEquals(f.validUntil, renewed.validUntil)
            assertTrue(first !== renewed)
            assertEquals(11_000L, first.validUntil)
            assertEquals(1, f.deadlines.pendingCount)
            val replacement = f.deadlines.tasks.single { it.pending }
            assertEquals(24_000L, replacement.delayMs)
            assertTrue(f.refresh(1))
            assertTrue(replacement.pending) // Identical deadlines do not churn the timer.
            f.validUntil = f.now + 5_000L
            assertTrue(f.refresh(1))
            assertFalse(replacement.pending)
            assertEquals(5_000L, f.deadlines.tasks.single { it.pending }.delayMs)
            assertEquals(f.validUntil, f.monitor.currentPresentation()?.validUntil)
            assertEquals(listOf(1L), f.builds.toList())
            assertEquals(1, f.installCalls.get())
            f.now = f.validUntil
            assertEquals(null, f.monitor.currentPresentation())
        }
    }

    @Test
    fun `a changed maintenance deadline cannot adopt a mismatched or expired native publication`() {
        for (mode in listOf("owner", "generation", "expired")) {
            withRevocationFixture { f ->
                val prior = requireNotNull(f.monitor.currentPresentation())
                val wake = f.deadlines.expiry()
                f.now = prior.validUntil
                f.validUntil = f.now + 24_000L
                when (mode) {
                    "owner" -> f.overrideStatusOwner = "rm1:" + "b".repeat(32) + ":1"
                    "generation" -> f.overrideStatusGeneration = prior.expectation.generation + 1
                    "expired" -> f.validUntil = f.now
                }
                f.onBuild = { throw scopedControlBusy() }
                wake.fireEvenIfCancelled()
                f.awaitIdle()
                assertEquals(mode, listOf(1L, 1L), f.builds.toList())
                assertEquals(mode, null, f.monitor.currentPresentation())
                assertEquals(mode, 1, f.installCalls.get())
                assertTrue(mode, f.deadlines.hasRetry())
            }
        }
    }

    @Test
    fun `expiry cannot reuse a cached snapshot when the current read fails`() {
        withRevocationFixture { f ->
            f.readFailure.set(true)
            f.deadlines.expiry().fireEvenIfCancelled()
            f.awaitIdle()
            awaitConfigurationCondition { f.deadlines.hasRetry() }
            assertEquals(listOf(1L), f.builds.toList())
            assertEquals(1L, f.monitor.statusSnapshot().reportFailures)
            assertEquals(AndroidRoutePlanRefreshState.Failed, f.refreshState())
            assertEquals("runtime telemetry action failed route_plan=expiry", f.lastLoggedError.get())
            f.commit(2, 'c')
            f.readFailure.set(false)
            f.deadlines.retry().fireEvenIfCancelled()
            f.awaitInstalled(2)
            assertEquals(listOf(1L, 2L), f.builds.toList())
            assertEquals(1L, f.monitor.statusSnapshot().reportFailures)
        }
    }

    @Test
    fun `observation burst shares pending retry and preserves the newest committed minimum`() {
        withRevocationFixture { f ->
            f.onBuild = { throw scopedControlBusy() }
            for (generation in 2L..33L) {
                f.commit(generation, 'c')
                val flow = custodyFlow("burst-$generation", ref = null)
                val sample = if (generation % 2 == 0L) {
                    flow.copy(state = "closed", closed = true, createdAt = 500L, closedAt = 1_000L, download = 2_048L)
                } else flow
                f.monitor.writeConnectionSnapshots(listOf(sample))
                f.awaitIdle()
            }
            assertEquals(listOf(1L, 2L), f.builds.toList())
            assertEquals(32L, f.monitor.statusSnapshot().observationsReported)
            assertEquals(0L, f.monitor.statusSnapshot().pendingEventBatches)
            assertEquals(250L, f.deadlines.retry().delayMs)
            assertEquals(1L, f.nativeGeneration())
            f.onBuild = {}
            f.deadlines.retry().fireEvenIfCancelled()
            f.awaitInstalled(33)
            assertEquals(listOf(1L, 2L, 33L), f.builds.toList())
            assertEquals(32L, f.monitor.statusSnapshot().observationsReported)
            assertEquals(0L, f.monitor.statusSnapshot().reportFailures)
            assertFalse(f.deadlines.hasRetry())
        }
    }

    @Test
    fun `a pending retry cannot delay a policy withdrawal from a new observation`() {
        withRevocationFixture { f ->
            f.onBuild = { throw scopedControlBusy() }
            f.commit(2, 'c')
            assertTrue(f.refresh(2))
            f.awaitIdle()
            awaitConfigurationCondition { f.deadlines.hasRetry() }
            val retry = f.deadlines.retry()
            f.commit(3, 'd', enabled = false)
            f.monitor.writeConnectionSnapshots(listOf(custodyFlow(ref = null)))
            f.awaitIdle()
            assertEquals(0L, f.nativeGeneration())
            assertFalse(retry.pending)
            retry.fireEvenIfCancelled()
            f.awaitIdle()
            assertEquals(listOf(1L, 2L), f.builds.toList())
            assertEquals(AndroidRoutePlanRefreshState.Idle, f.refreshState())
        }
    }

    @Test
    fun `continuous scoped contention reports one failure at retry exhaustion`() {
        withRevocationFixture { f ->
            f.commit(2, 'c')
            f.onBuild = { throw scopedControlBusy() }
            assertTrue(f.refresh(2))
            f.awaitIdle()
            repeat(AndroidRoutePlanSnapshotRetry.MAX_ATTEMPTS) { attempt ->
                awaitConfigurationCondition { f.deadlines.hasRetry() }
                assertEquals(0L, f.monitor.statusSnapshot().reportFailures)
                val retry = f.deadlines.retry()
                assertEquals(250L shl attempt, retry.delayMs)
                retry.fireEvenIfCancelled()
                f.awaitIdle()
            }
            awaitConfigurationCondition { f.monitor.statusSnapshot().reportFailures > 0 }
            val status = f.monitor.statusSnapshot()
            assertEquals(1L, status.reportFailures)
            assertTrue(status.lastError.contains("retry budget or deadline capacity exhausted"))
            assertEquals(AndroidRoutePlanRefreshState.Failed, f.refreshState())
            assertFalse(f.deadlines.hasRetry())
            assertEquals(1, f.installCalls.get())
        }
    }

    private fun scopedControlBusy() = AndroidDefinitiveHostInternalCoreException(
        ErrorCode.ERROR_CODE_UNAVAILABLE, ErrorOrigin.ERROR_ORIGIN_CORE,
        "Typed control contention", retryable = true,
        violations = listOf(FieldViolation.newBuilder().setField("build_route_plan_snapshot.scoped_control_busy").build()),
    )

    @Test
    fun `typed Core busy keeps safe same-source publication and existing retry rereads fresh generation`() {
        withRevocationFixture { f ->
            val oldDeadline = f.deadlines.expiry()
            val network = f.nativeNetwork()
            f.commit(2, 'c')
            f.busyBuildOnce.set(true)
            assertTrue(f.refresh(2))
            f.awaitIdle()
            awaitConfigurationCondition { f.deadlines.hasRetry() }
            assertEquals(listOf(1L, 2L), f.builds.toList())
            assertEquals(1L, f.nativeGeneration())
            assertEquals(network, f.nativeNetwork())
            assertEquals(1, f.installCalls.get())
            assertEquals(0, f.clearCalls.get())
            assertEquals(0, f.ownerClearCalls.get())
            assertTrue(oldDeadline.pending)
            assertEquals(AndroidRoutePlanRefreshState.Failed, f.refreshState())
            // An unrelated UNAVAILABLE without the scoped-control field remains a failure.
            awaitConfigurationCondition { f.monitor.statusSnapshot().reportFailures > 0 }
            assertEquals(1L, f.monitor.statusSnapshot().reportFailures)
            assertEquals(0L, f.monitor.statusSnapshot().probeRun)
            val retry = f.deadlines.retry()
            assertEquals(250L, retry.delayMs)
            val readsBeforeRetry = f.sourceReads.get()
            f.onBuild = { runtime ->
                assertEquals(3L, runtime.stateVersion.generation)
                assertTrue(f.sourceReads.get() > readsBeforeRetry)
            }
            f.commit(3, 'c') // Same configuration/network; fresh Core state, not a replayed payload.
            retry.fireEvenIfCancelled()
            f.awaitInstalled(3)
            assertEquals(listOf(1L, 2L, 3L), f.builds.toList())
            assertTrue(f.sourceReads.get() > readsBeforeRetry)
            assertEquals(network, f.nativeNetwork())
            assertEquals(2, f.installCalls.get())
            assertEquals(0, f.clearCalls.get())
            assertEquals(0, f.ownerClearCalls.get())
            assertEquals(0L, f.monitor.statusSnapshot().probeRun)
            assertFalse(oldDeadline.pending)
            assertEquals(1, f.deadlines.pendingCount)
        }
    }

    @Test
    fun `stopped monitor ignores cancelled typed Core busy retry without rereading or publishing`() {
        withRevocationFixture { f ->
            f.commit(2, 'c')
            f.busyBuildOnce.set(true)
            assertTrue(f.refresh(2))
            f.awaitIdle()
            awaitConfigurationCondition { f.deadlines.hasRetry() }
            val retry = f.deadlines.retry()
            assertEquals(250L, retry.delayMs)
            f.monitor.stop()
            assertFalse(retry.pending)
            val reads = f.sourceReads.get()
            val builds = f.builds.toList()
            val installs = f.installCalls.get()
            f.commit(3, 'c')
            retry.fireEvenIfCancelled()
            assertEquals(reads, f.sourceReads.get())
            assertEquals(builds, f.builds.toList())
            assertEquals(installs, f.installCalls.get())
            assertEquals(0, f.deadlines.pendingCount)
            assertEquals(0L, f.monitor.statusSnapshot().probeRun)
        }
    }

    @Test
    fun `same configuration hash in a recovered Core lineage revokes old authority even if rebuilding fails`() {
        withRevocationFixture { f ->
            f.commitOtherLineage(2, 'c')
            f.onBuild = { error("recovered-lineage OP141 unavailable") }
            assertTrue(f.monitor.requestRoutePlanSnapshotRefresh(testCoreStateVersion(2, TEST_OTHER_CORE_LINEAGE)))
            f.awaitIdle()
            assertEquals(0L, f.nativeGeneration())
            assertEquals(1, f.installCalls.get())
            assertEquals(AndroidRoutePlanRefreshState.Failed, f.refreshState())
            assertTrue(f.clearCalls.get() > 0)
        }
    }

    @Test
    fun `old queued install and deadline are inert while coalesced new epoch recovers with bounded retry`() {
        withRevocationFixture { f ->
            val oldDeadline = f.deadlines.expiry()
            val blocker = f.blockEventLane()
            try {
                f.commit(2, 'd')
                assertTrue(f.refresh(2)) // queued behind an unrelated real running claim
                assertEquals(0L, f.nativeGeneration())
                f.commit(3, 'e')
                assertFalse(f.refresh(3)) // same install key is held by the old queued claim
                assertEquals(1, f.telemetry.snapshot().coalescedCount.toInt())
                assertTrue(f.deadlines.hasRetry())
                oldDeadline.fireEvenIfCancelled()
                assertEquals(listOf(1L), f.builds.toList())
            } finally { blocker.countDown() }
            f.awaitIdle()
            assertEquals(listOf(1L), f.builds.toList())
            assertEquals(0L, f.nativeGeneration())
            f.deadlines.retry().fireEvenIfCancelled()
            f.awaitInstalled(3)
            assertEquals(listOf(1L, 3L), f.builds.toList())
            assertEquals(1, f.deadlines.pendingCount)
        }
    }

    @Test
    fun `a retry coalesced with a revoked queued install keeps its recovery deadline`() {
        withRevocationFixture { f ->
            val blocker = f.blockEventLane()
            try {
                f.commit(2, 'd')
                assertTrue(f.refresh(2))
                f.commit(3, 'e')
                assertFalse(f.refresh(3))
                val retry = f.deadlines.retry()
                assertEquals(250L, retry.delayMs)
                retry.fireEvenIfCancelled()
                assertEquals(2L, f.telemetry.snapshot().coalescedCount)
            } finally { blocker.countDown() }
            f.awaitIdle()
            assertEquals(0L, f.nativeGeneration())
            assertTrue("revoked work cannot publish the newer configuration", f.deadlines.hasRetry())
            val next = f.deadlines.retry()
            assertEquals(500L, next.delayMs)
            f.commit(4, 'e')
            next.fireEvenIfCancelled()
            f.awaitInstalled(4)
            assertEquals(listOf(1L, 4L), f.builds.toList())
            assertEquals(0L, f.monitor.statusSnapshot().reportFailures)
        }
    }

    @Test
    fun `cancelled old configuration retry cannot build or disturb the replacement deadline`() {
        withRevocationFixture { f ->
            f.commit(2, 'd')
            f.busyBuildOnce.set(true)
            assertTrue(f.refresh(2))
            f.awaitIdle()
            awaitConfigurationCondition { f.deadlines.hasRetry() }
            val oldRetry = f.deadlines.retry()
            assertEquals(250L, oldRetry.delayMs)
            f.commit(3, 'e')
            assertTrue(f.refresh(3))
            f.awaitInstalled(3)
            assertFalse(oldRetry.pending)
            val builds = f.builds.toList()
            val reads = f.sourceReads.get()
            val installs = f.installCalls.get()
            oldRetry.fireEvenIfCancelled()
            f.awaitIdle()
            assertEquals(builds, f.builds.toList())
            assertEquals(reads, f.sourceReads.get())
            assertEquals(installs, f.installCalls.get())
            assertEquals(3L, f.nativeGeneration())
            assertEquals(AndroidRoutePlanRefreshState.Ready, f.refreshState())
            assertEquals(1, f.deadlines.pendingCount)
            assertEquals(0L, f.monitor.statusSnapshot().probeRun)
        }
    }

    @Test
    fun `late running Core build cannot install or restore an old expiry after revocation`() {
        withRevocationFixture { f ->
            val entered = CountDownLatch(1)
            val release = CountDownLatch(1)
            f.onBuild = { source ->
                if (source.stateVersion.generation == 2L) {
                    entered.countDown()
                    assertTrue(release.await(5, TimeUnit.SECONDS))
                }
            }
            f.commit(2, 'd')
            assertTrue(f.refresh(2))
            assertTrue(entered.await(5, TimeUnit.SECONDS))
            try {
                f.commit(3, 'e')
                assertFalse(f.refresh(3)) // coalesced with the old running claim
                assertEquals(0L, f.nativeGeneration())
            } finally { release.countDown() }
            f.awaitIdle()
            assertEquals(1, f.installCalls.get())
            assertFalse(f.refreshState() == AndroidRoutePlanRefreshState.Ready)
            assertFalse(f.deadlines.tasks.any { it.pending && it.delayMs == 10_000L })
            f.deadlines.retry().fireEvenIfCancelled()
            f.awaitInstalled(3)
            assertEquals(2, f.installCalls.get())
        }
    }

    @Test
    fun `late close planning cannot revoke a queued same configuration grant refresh`() {
        withRevocationFixture { f ->
            val planned = CountDownLatch(1)
            val release = CountDownLatch(1)
            val closed = custodyFlow(ref = null).copy(
                state = "closed", closed = true, createdAt = 500L, closedAt = 1_000L, download = 2_048L,
            )
            f.onPlan = { snapshot, host ->
                // Hold only the last OP123 result. OP118 already accepted this closure.
                if (host == closed.host && snapshot.stateVersion.generation == 1L) {
                    planned.countDown()
                    check(release.await(5, TimeUnit.SECONDS))
                }
            }
            try {
                f.monitor.writeConnectionSnapshots(listOf(closed))
                assertTrue("close-time plan never reached OP123", planned.await(5, TimeUnit.SECONDS))
                // The grant commit raises the floor outside the blocked telemetry lane.
                // Its publication queues behind the older connection event.
                f.commit(2, 'c')
                assertTrue(f.refresh(2))
                assertEquals(1L, f.nativeGeneration())
            } finally {
                release.countDown()
            }
            f.awaitIdle()
            val status = f.monitor.statusSnapshot()
            assertEquals(status.lastError, 0L, status.reportFailures)
            assertEquals(1L, status.observationsReported)
            assertEquals(0L, status.pendingEventBatches)
            assertEquals(0L, status.droppedEventBatches)
            assertEquals(0, f.clearCalls.get())
            assertEquals(listOf(1L, 2L), f.builds.toList())
            assertEquals(2L, f.nativeGeneration())
            assertEquals(AndroidRoutePlanRefreshState.Ready, f.refreshState())
        }
    }

    @Test
    fun `new committed generation behind a running same configuration build is retried without another request`() {
        withRevocationFixture { f ->
            val entered = CountDownLatch(1)
            val release = CountDownLatch(1)
            f.onBuild = { source ->
                if (source.stateVersion.generation == 2L) {
                    entered.countDown()
                    assertTrue(release.await(5, TimeUnit.SECONDS))
                }
            }
            f.commit(2, 'c') // Same executable configuration, first independent grant commit.
            assertTrue(f.refresh(2))
            assertTrue(entered.await(5, TimeUnit.SECONDS))
            try {
                f.commit(3, 'c') // A second grant advances only the committed Core generation.
                assertFalse(f.refresh(3)) // The original publication still owns the lane.
                assertEquals(1L, f.nativeGeneration())
            } finally { release.countDown() }
            f.awaitIdle()
            assertEquals(listOf(1L, 2L), f.builds.toList())
            awaitConfigurationCondition { f.deadlines.hasRetry() }
            assertTrue("new committed authority was dropped behind the running publication", f.deadlines.hasRetry())
            val retry = f.deadlines.retry()
            assertEquals(250L, retry.delayMs) // Use the existing bounded retry, no new budget.
            retry.fireEvenIfCancelled()
            f.awaitInstalled(3)
            assertEquals(listOf(1L, 2L, 3L), f.builds.toList())
            assertEquals(2, f.installCalls.get()) // The obsolete generation2 never publishes.
            assertEquals(0L, f.monitor.statusSnapshot().probeRun)
        }
    }

    @Test
    fun `latest committed generation coalesces without resetting the existing retry budget`() {
        withRevocationFixture { f ->
            val entered = CountDownLatch(1)
            val release = CountDownLatch(1)
            f.onBuild = { source ->
                if (source.stateVersion.generation == 2L) {
                    entered.countDown()
                    assertTrue(release.await(5, TimeUnit.SECONDS))
                }
            }
            f.commit(2, 'c')
            assertTrue(f.refresh(2))
            assertTrue(entered.await(5, TimeUnit.SECONDS))
            try {
                f.commit(3, 'c')
                assertFalse(f.refresh(3))
                f.commit(4, 'c')
                assertFalse(f.refresh(4))
            } finally { release.countDown() }
            f.awaitIdle()
            awaitConfigurationCondition { f.deadlines.hasRetry() }
            assertEquals(listOf(1L, 2L), f.builds.toList())
            val retry = f.deadlines.retry()
            assertEquals(250L, retry.delayMs)
            f.busyBuildOnce.set(true)
            val reads = f.sourceReads.get()
            retry.fireEvenIfCancelled()
            f.awaitIdle()
            awaitConfigurationCondition { f.deadlines.hasRetry() }
            assertEquals(listOf(1L, 2L, 4L), f.builds.toList())
            assertTrue(f.sourceReads.get() > reads)
            assertEquals(1L, f.nativeGeneration())
            val next = f.deadlines.retry()
            awaitConfigurationCondition { f.lastLoggedError.get().endsWith("route_plan=retry") }
            assertEquals(500L, next.delayMs) // Same owner/configuration/network keeps its burst.
            next.fireEvenIfCancelled()
            f.awaitInstalled(4)
            assertEquals(listOf(1L, 2L, 4L, 4L), f.builds.toList())
            assertEquals(2, f.installCalls.get())
            assertEquals(1, f.deadlines.pendingCount) // Only the new actual expiry remains.
            assertEquals(0L, f.monitor.statusSnapshot().probeRun)
        }
    }

    @Test
    fun `stop invalidates latest committed demand and its original retry callback`() {
        withRevocationFixture { f ->
            val entered = CountDownLatch(1)
            val release = CountDownLatch(1)
            f.onBuild = { source ->
                if (source.stateVersion.generation == 2L) {
                    entered.countDown()
                    assertTrue(release.await(5, TimeUnit.SECONDS))
                }
            }
            f.commit(2, 'c')
            assertTrue(f.refresh(2))
            assertTrue(entered.await(5, TimeUnit.SECONDS))
            try {
                f.commit(3, 'c')
                assertFalse(f.refresh(3))
            } finally { release.countDown() }
            f.awaitIdle()
            awaitConfigurationCondition { f.deadlines.hasRetry() }
            val retry = f.deadlines.retry()
            f.monitor.stop()
            val reads = f.sourceReads.get()
            val builds = f.builds.toList()
            val installs = f.installCalls.get()
            f.commit(4, 'c')
            assertFalse(f.refresh(4))
            retry.fireEvenIfCancelled()
            assertEquals(reads, f.sourceReads.get())
            assertEquals(builds, f.builds.toList())
            assertEquals(installs, f.installCalls.get())
            assertEquals(0, f.deadlines.pendingCount)
            assertEquals(0L, f.monitor.statusSnapshot().probeRun)
        }
    }

    @Test
    fun `new committed minimum during deadline cancellation cannot be lowered by the earlier read`() {
        withRevocationFixture { f ->
            val gate = f.deadlines.blockNextCancel()
            f.commit(2, 'd')
            val result = AtomicReference<Boolean?>()
            val failure = AtomicReference<Throwable?>()
            val worker = Thread {
                try { result.set(f.refresh(2)) } catch (error: Throwable) { failure.set(error) }
            }
            worker.start()
            assertTrue(gate.entered.await(5, TimeUnit.SECONDS))
            try {
                f.commit(3, 'e')
                assertFalse(f.refresh(3)) // advances the floor, but revocation is still in progress
            } finally { gate.release.countDown() }
            worker.join(5_000L)
            assertFalse(worker.isAlive)
            assertEquals(null, failure.get())
            assertEquals(false, result.get())
            assertEquals(0L, f.nativeGeneration())
            assertEquals(listOf(1L), f.builds.toList())
            assertEquals(AndroidRoutePlanRefreshState.Failed, f.refreshState())
            f.commit(2, 'd') // an old read must still be rejected after cancellation finishes
            assertFalse(f.refresh(2))
            assertEquals(listOf(1L), f.builds.toList())
            f.commit(3, 'e')
            assertTrue(f.refresh(3))
            f.awaitInstalled(3)
        }
    }
}

private inline fun withRevocationFixture(action: (ConfigurationRevocationFixture) -> Unit) {
    val fixture = ConfigurationRevocationFixture()
    try { action(fixture) } finally { fixture.monitor.stop() }
}

private class ConfigurationRevocationFixture(
    smartRouting: Boolean = true,
    ordinaryBinding: Boolean = false,
    ordinaryDNSApplied: Boolean = true,
    loseNetworkAtSubscription: Boolean = false,
    policyEnabled: Boolean = true,
    initialSelectorControlRevision: Long = 0L,
    initialOverriddenSelectorGroups: Set<String> = emptySet(),
    routePlanPorts: Boolean = true,
    selectorControl: AndroidMihomoSelectorControl = AndroidMihomoSelectorControl(),
    deadlinePort: AndroidRuntimeMonitorTelemetryDeadlinePort? = null,
) {
    init { NetpilotLog.setLevel("error") }
    private val source = AtomicReference(snapshot(1, 'c').let { it.copy(policy = it.policy.copy(enabled = policyEnabled)) })
    val readFailure = AtomicBoolean(false)
    val sourceReads = AtomicInteger(0)
    val busyBuildOnce = AtomicBoolean(false)
    val installFailure = AtomicBoolean(false)
    val invalidInstallReceipt = AtomicBoolean(false)
    val clearFailure = AtomicBoolean(false)
    val clearNoOp = AtomicBoolean(false)
    val invalidStatus = AtomicBoolean(false)
    @Volatile var now = 1_000L
    @Volatile var validUntil = 11_000L
    @Volatile var scopeReviewAt: Long? = null
    @Volatile var overrideStatusOwner: String? = null
    @Volatile var overrideStatusGeneration: Long? = null
    val installCalls = AtomicInteger(0)
    val loggedErrors = AtomicInteger(0)
    val lastLoggedError = AtomicReference("")
    val clearCalls = AtomicInteger(0)
    val ownerClearCalls = AtomicInteger(0)
    val boundOwner = AtomicReference("")
    val boundArtifactHash = AtomicReference("")
    val builds: MutableList<Long> = Collections.synchronizedList(mutableListOf())
    @Volatile var onBuild: (AndroidRuntimeSnapshot) -> Unit = {}
    @Volatile var onPlan: (AndroidRuntimeSnapshot, String) -> Unit = { _, _ -> }
    private val nativeInstalled = AtomicReference<AndroidCoreRoutePlanSnapshot?>(null)
    val deadlines = ConfigurationRevocationDeadlines()
    private val network = AtomicReference<AndroidRoutingNetworkContext?>(CUSTODY_WIFI)
    val networkChanges = ConfigurationRevocationNetworkChanges {
        if (loseNetworkAtSubscription) network.set(null)
    }
    val telemetry = AndroidRuntimeMonitorTelemetryOwner(poisonProcess = { error(it) })
    private val owner = exactRuntimeTestOwner(smartRouting = smartRouting,
        sourceStateVersion = testCoreStateVersion(1),
        configSHA256 = if (ordinaryBinding) AndroidTunnelSessionCanonicalPolicy.configHash("{}") else "2".repeat(64))
    val ordinaryDNS = ConfigurationOrdinaryDNSNative("sha256:${owner.artifact.configSHA256}")
    private val ordinaryApplied = AndroidDNSAppliedContextStore(ordinaryDNS).also {
        if (ordinaryDNSApplied) it.publish(ordinaryKey(CUSTODY_WIFI), ordinaryDNS.publication)
    }
    private val ordinaryCapture = AndroidDNSMonitorCapture(ordinaryDNS, ordinaryApplied)
    private val ordinaryApplySource = if (ordinaryBinding) requireNotNull(AndroidAppliedArtifactSourceReceipt.fromCompilation(
        AndroidCoreExecutableArtifactSnapshot(CUSTODY_PROFILE, owner.artifact.sourceStateVersion, owner.artifact.sha256,
            owner.artifact.smartRouting, custodyHash('e'), source.get().configurationRevision),
        AndroidPlatformTunnelSessionMaterialization(owner.sessionCursor, owner.artifact, "{}", CUSTODY_PROFILE, 39100))) else null
    val ordinaryBindCalls = AtomicInteger(0)
    val ordinaryBindFailOnce = AtomicBoolean(false)
    val ordinaryBoundCapture = AtomicReference<AndroidDNSCaptureSource?>(null)
    val ordinaryBoundNetwork = AtomicReference<AndroidRoutingNetworkContext?>(null)
    private val ordinaryPort = object : AndroidOrdinaryRouteObservationPort {
        override fun bind(provenance: AndroidRuntimeEvidenceProvenance, snapshot: AndroidRuntimeSnapshot, network: AndroidRoutingNetworkContext): Boolean =
            error("original apply receipt required")
        override fun bindAppliedSource(provenance: AndroidRuntimeEvidenceProvenance, source: AndroidAppliedArtifactSourceReceipt?, network: AndroidRoutingNetworkContext): Boolean {
            ordinaryBindCalls.incrementAndGet()
            if (ordinaryBindFailOnce.compareAndSet(true, false)) {
                // Native's second validation can revoke the old binding before
                // returning failure; a Host success cache must not survive that.
                ordinaryBoundCapture.set(null)
                ordinaryBoundNetwork.set(null)
                return false
            }
            check(source?.matches(provenance.profileID, provenance.owner.artifact) == true)
            ordinaryBoundCapture.set(requireNotNull(ordinaryDNS.source))
            ordinaryBoundNetwork.set(network)
            return true
        }
        override fun clear(ownerEpoch: String) { ordinaryBoundCapture.set(null) }
    }
    private val native = object : AndroidMihomoRoutePlanSnapshotNativePort {
        override fun install(payload: String): String = error("exact owner API required")
        override fun installForOwner(payload: String, ownerEpoch: String): String {
            assertEquals(boundOwner.get(), ownerEpoch)
            installCalls.incrementAndGet()
            if (installFailure.get()) error("native installation unavailable")
            val value = JSONObject(payload)
            val generation = value.getLong("generation")
            val built = built(snapshot(generation, value.getString("revision").single()))
            nativeInstalled.set(built)
            if (invalidInstallReceipt.get()) return "{}" // side effect happened, receipt is untrustworthy
            return JSONObject().put("content_sha256", built.expectation.contentSHA256)
                .put("disposition", "installed").put("generation", generation).put("plan_count", 0)
                .put("owner_epoch", ownerEpoch).toString()
        }
        override fun status(): String {
            if (invalidStatus.get()) return "{}"
            val installed = nativeInstalled.get() ?: return """{"installed":false}"""
            val expected = installed.expectation
            return JSONObject().put("installed", true).put("valid_until_unix_ms", validUntil)
                .apply { scopeReviewAt?.let { put("scoped_review_at_unix_ms", it) } }
                .put("android_network_generation", expected.androidNetworkGeneration).put("network_generation", expected.networkGeneration)
                .put("generation", overrideStatusGeneration ?: expected.generation).put("content_sha256", expected.contentSHA256)
                .put("default_entry_absent", true).put("default_plan", JSONObject.NULL)
                .put("catalog_identity_sha256", custodyHash('f')).put("template_count", 0)
                .put("target_plan_count", 0).put("overlay_plan_count", 0).put("fixed_operation_count", 0)
                .put("enforcement_mode", "observe").put("profile_id", CUSTODY_PROFILE)
                .put("profile_content_sha256", custodyHash('e')).put("graph_sha256", custodyHash('b'))
                .put("policy_sha256", custodyHash('c')).put("network_context_id", expected.networkContextID)
                .put("plan_count", 0).put("dropped_plan_count", 0).put("source_plan_count", 0)
                .put("owner_epoch", overrideStatusOwner ?: boundOwner.get()).toString()
        }
        override fun clear() {
            clearCalls.incrementAndGet()
            if (clearFailure.get()) error("native clear unavailable")
            if (!clearNoOp.get()) nativeInstalled.set(null)
        }
    }
    private val evidence = object : AndroidRuntimeEvidencePort {
        override fun reportMetricSamples(profileID: String, samples: List<MetricSample>) =
            AndroidMetricSampleReportReceipt("metrics", AndroidRuntimeEvidenceCounts(samples.size, 0, 0),
                AndroidMetricSampleCommitEvidence(profileID, source.get().stateVersion, false, null, null))
        override fun reportRuntimeObservations(profileID: String, observations: List<RuntimeObservation>) =
            AndroidRuntimeObservationReportReceipt("observations", AndroidRuntimeEvidenceCounts(observations.size, 0, 0), source.get().stateVersion)
    }
    val monitor = RuntimeConnectionMonitor(
        profileID = CUSTODY_PROFILE, sessionRef = owner.sessionCursor.ref, artifactOwner = owner,
        appliedSourceReceipt = ordinaryApplySource,
        runtimeEvidencePort = evidence,
        runtimeSnapshotProvider = AndroidRuntimeSnapshotProvider {
            sourceReads.incrementAndGet()
            if (readFailure.get()) error("Core snapshot read unavailable")
            source.get()
        },
        runtimePathPlanner = AndroidRuntimePathPlanningPort { runtime, host ->
            val snapshot = checkNotNull(runtime)
            onPlan(snapshot, host)
            RuntimePathPlanDecision(
                RuntimePathSelection(snapshot.availablePaths, RuntimePathPlanSource.RUNTIME_PATH_PLAN_SOURCE_RUNTIME_POLICY),
                RuntimeMatchKey("MATCH", ""),
                RuntimeProbePolicy(true, "error", 2, 5_000, "auto"),
            )
        },
        commandClientFactory = RuntimeCommandClientFactory { error("manual connected JVM fixture") },
        connectionOwner = ConfigurationRevocationConnectionOwner,
        telemetryOwner = telemetry,
        routePlanSnapshotCore = if (routePlanPorts) AndroidRuntimeRoutePlanSnapshotPort { runtime ->
            check(runtime.policy.enabled) { "disabled canonical policy must not enter catalog build" }
            builds += runtime.stateVersion.generation
            if (busyBuildOnce.compareAndSet(true, false)) {
                throw AndroidDefinitiveHostInternalCoreException(
                    ErrorCode.ERROR_CODE_UNAVAILABLE, ErrorOrigin.ERROR_ORIGIN_CORE,
                    "Core snapshot publication busy", retryable = true, violations = emptyList(),
                )
            }
            onBuild(runtime)
            built(runtime)
        } else null,
        routePlanSnapshotInstaller = if (routePlanPorts) AndroidMihomoRoutePlanSnapshotInstaller(native) else null,
        ordinaryObservations = ordinaryPort.takeIf { ordinaryBinding },
        dnsCapture = ordinaryCapture.takeIf { ordinaryBinding },
        dnsEvidenceCore = if (ordinaryBinding) object : AndroidRuntimeDNSEvidencePort {
            override fun prepareDNSEvidence(provenance: AndroidRuntimeEvidenceProvenance, scope: RuntimeDNSReportScope,
                buffer: RuntimeDNSBufferSnapshot, entries: List<RuntimeDNSBufferedEvent>, batchID: String): AndroidPreparedHostInternalCoreCall<AndroidRuntimeDNSEvidenceReceipt> =
                error("controlled Host test stops before DNS reporting")
        } else null,
        nativeDNSObservations = object : AndroidNativeDNSPort {
            // The test exercises actual monitor preparation before any buffer
            // read. It injects no telemetry, business, Core receipt or Native ACK.
            override fun read(limit: Int): String = error("controlled Host test stops after source preparation")
            override fun status(): String = error("no DNS buffer read")
            override fun acknowledge(encoded: String): String = error("no DNS ACK")
        },
        routeCatalogOwner = object : AndroidRuntimeRouteCatalogOwnerPort {
            override fun bind(ownerEpoch: String, artifactSHA256: String) {
                require(artifactSHA256 == "sha256:${owner.artifact.configSHA256}")
                boundArtifactHash.set(artifactSHA256)
                boundOwner.set(ownerEpoch)
            }
            override fun clear(ownerEpoch: String) {
                if (boundOwner.get() == ownerEpoch) boundOwner.set("")
                ownerClearCalls.incrementAndGet()
            }
        },
        routePlanNetworkContextProvider = network::get,
        routePlanNetworkChanges = networkChanges,
        routePlanDeadlines = deadlinePort ?: deadlines, nowMs = { now },
        logWarning = {}, logError = { message, _ -> lastLoggedError.set(message); loggedErrors.incrementAndGet() },
        initialSelectorControlRevision = initialSelectorControlRevision,
        selectorControl = selectorControl,
        initialOverriddenSelectorGroups = initialOverriddenSelectorGroups,
    )
    init {
        monitor.start()
        monitor.connected()
        if (policyEnabled && routePlanPorts) awaitInstalled(1) else awaitIdle()
    }
    fun commit(generation: Long, revision: Char, enabled: Boolean = true, selectorRevision: Long = 0, overrides: Map<String, String> = emptyMap()) {
        source.set(snapshot(generation, revision).let {
            it.copy(policy = it.policy.copy(enabled = enabled), selectorControlRevision = selectorRevision, selectorOverrides = overrides)
        })
    }
    fun dropOrdinaryCapture() = ordinaryDNS.clear(requireNotNull(ordinaryDNS.source).ownerEpoch)
    fun wakeOrdinaryDNS() {
        // Match the existing private 2s target-evidence wake; no new timer/API.
        val wake = synchronized(deadlines.tasks) { deadlines.tasks.last { it.pending && it.delayMs == 2_000L } }
        wake.fireEvenIfCancelled()
        awaitIdle()
    }
    fun changeOrdinaryNetwork(value: AndroidRoutingNetworkContext) {
        ordinaryApplied.publish(ordinaryKey(value), ordinaryDNS.publication)
        changeNetwork(value)
    }
    private fun ordinaryKey(value: AndroidRoutingNetworkContext) = AndroidUnderlayKey(AndroidVpnPhysicalEpoch(1, 1),
        value.androidNetworkGeneration, value.revision, value.dnsEpoch)
    fun commitOtherLineage(generation: Long, revision: Char) {
        source.set(snapshot(generation, revision).copy(stateVersion = testCoreStateVersion(generation, TEST_OTHER_CORE_LINEAGE)))
    }
    fun refresh(generation: Long) = monitor.requestRoutePlanSnapshotRefresh(testCoreStateVersion(generation))
    fun nativeGeneration() = nativeInstalled.get()?.expectation?.generation ?: 0L
    fun nativeNetwork() = nativeInstalled.get()?.planningNetworkContext
    fun changeNetwork(value: AndroidRoutingNetworkContext?) {
        network.set(value)
        networkChanges.currentCallback()()
    }
    fun refreshState() = monitor.statusSnapshot().adaptiveRoutePlanRefreshState
    fun awaitIdle() = awaitConfigurationCondition { telemetry.snapshot().activeTasks.isEmpty() }
    fun awaitInstalled(generation: Long) {
        awaitConfigurationCondition { nativeGeneration() == generation && telemetry.snapshot().activeTasks.isEmpty() }
        assertEquals(AndroidRoutePlanRefreshState.Ready, refreshState())
    }
    fun blockEventLane(): CountDownLatch {
        val entered = CountDownLatch(1)
        val release = CountDownLatch(1)
        val admitted = telemetry.admit(checkNotNull(telemetry.snapshot().currentLease),
            AndroidRuntimeMonitorTelemetryKind.Event, "revocation-test-blocker", {}, {
                entered.countDown()
                assertTrue(release.await(5, TimeUnit.SECONDS))
            })
        assertTrue(admitted is AndroidRuntimeMonitorTelemetryAdmission.Accepted)
        assertTrue(entered.await(5, TimeUnit.SECONDS))
        return release
    }
    private fun built(runtime: AndroidRuntimeSnapshot): AndroidCoreRoutePlanSnapshot {
        val generation = runtime.stateVersion.generation
        val hash = "sha256:" + generation.toString(16).padStart(64, '0')
        val currentNetwork = network.get()
        return AndroidCoreRoutePlanSnapshot(
            JSONObject().put("generation", generation).put("revision", runtime.configurationRevision.last().toString()).toString(),
            AndroidRoutePlanSnapshotExpectation(currentNetwork?.androidNetworkGeneration ?: 0,
                currentNetwork?.revision ?: 1, generation, hash, CUSTODY_PROFILE,
                custodyHash('b'), custodyHash('c'), "network:wifi", 0, 0),
            runtime.stateVersion, currentNetwork, runtime.configurationRevision,
        )
    }
    private fun snapshot(generation: Long, revision: Char): AndroidRuntimeSnapshot {
        val paths = listOf(AndroidRuntimePath("direct"))
        return AndroidRuntimeSnapshot(CUSTODY_PROFILE, testCoreStateVersion(generation),
            AndroidRuntimePolicySnapshot(true, paths, "balanced", "error", 60, 2, 5_000, "auto", 0),
            paths, emptyList(), emptyList(), custodyHash(revision))
    }
}

/** Same existing DNS port/shape as AndroidDNSCaptureTest, no JNI or telemetry. */
private class ConfigurationOrdinaryDNSNative(private val artifact: String) : AndroidNativeDNSCapturePort {
    val publication = "b".repeat(32)
    @Volatile var source: AndroidDNSCaptureSource? = null
    private val installs = AtomicInteger(0)
    override fun status() = """{"runtime_token":"${"f".repeat(32)}","system_dns_publication_token":"$publication","loaded_artifact_sha256":"$artifact","source":${source?.json() ?: "{}"},"configured_resolver_available":true,"supported_transport_scope":"configured_ip_direct_udp_tcp_only"}"""
    override fun install(encoded: String): String {
        val fields = BoundedNativeJSON(encoded).objectValue()
        assertEquals(publication, fields.string("expected_system_dns_publication_token"))
        source = AndroidDNSCaptureSource.fromFields(fields["source"].nativeObject())
            .copy(captureID = installs.incrementAndGet().toString(16).padStart(32, '0'))
        return status()
    }
    override fun clear(ownerEpoch: String) { if (source?.ownerEpoch == ownerEpoch) source = null }
    override fun invalidatePublication(publicationToken: String) { assertEquals(publication, publicationToken); source = null }
}

private class ConfigurationRevocationNetworkChanges(
    private val beforeSubscribe: () -> Unit,
) : AndroidRoutingNetworkContextChangePort {
    private val callback = AtomicReference<(() -> Unit)?>(null)
    val activeSubscriptions = AtomicInteger(0)
    override fun subscribe(onChange: () -> Unit): AutoCloseable {
        beforeSubscribe()
        check(callback.compareAndSet(null, onChange))
        activeSubscriptions.incrementAndGet()
        return AutoCloseable {
            if (callback.compareAndSet(onChange, null)) activeSubscriptions.decrementAndGet()
        }
    }
    fun currentCallback(): () -> Unit = checkNotNull(callback.get())
}

private object ConfigurationRevocationConnectionOwner : AndroidRuntimeMonitorConnectionOwnerPort {
    override fun launch(acceptTicket: (AndroidRuntimeMonitorConnectionTicket) -> Boolean, task: () -> Unit): AndroidRuntimeMonitorConnectionAdmission {
        val ticket = AndroidRuntimeMonitorConnectionTicket(1)
        check(acceptTicket(ticket))
        return AndroidRuntimeMonitorConnectionAdmission.Admitted(ticket)
    }
    override fun stop(ticket: AndroidRuntimeMonitorConnectionTicket, timeoutMs: Long) =
        AndroidRuntimeMonitorConnectionStopResult(AndroidRuntimeMonitorConnectionStopKind.Stopped, "JVM fixture")
    override fun snapshot() = AndroidRuntimeMonitorConnectionOwnerSnapshot(null, true, false, null)
}

private class ConfigurationRevocationDeadlines : AndroidRuntimeMonitorTelemetryDeadlinePort {
    class CancelGate(val entered: CountDownLatch = CountDownLatch(1), val release: CountDownLatch = CountDownLatch(1))
    class Task(val delayMs: Long, private val action: () -> Unit) {
        @Volatile var pending = true
        fun fireEvenIfCancelled() { pending = false; action() }
    }
    val tasks: MutableList<Task> = Collections.synchronizedList(mutableListOf())
    private val cancelGate = AtomicReference<CancelGate?>(null)
    val pendingCount get() = synchronized(tasks) { tasks.count { it.pending } }
    fun expiry() = synchronized(tasks) { tasks.last { it.pending && it.delayMs == 10_000L } }
    fun retry() = synchronized(tasks) { tasks.last { it.pending && it.delayMs in 250L..8_000L } }
    fun hasRetry() = synchronized(tasks) { tasks.any { it.pending && it.delayMs in 250L..8_000L } }
    fun blockNextCancel() = CancelGate().also { check(cancelGate.compareAndSet(null, it)) }
    override fun schedule(delayMs: Long, action: () -> Unit): AndroidBoundedDeadlineHandle {
        val task = Task(delayMs, action)
        tasks += task
        return object : AndroidBoundedDeadlineHandle {
            override fun cancelAndAwait(timeoutMs: Long): Boolean {
                task.pending = false
                cancelGate.getAndSet(null)?.let { gate ->
                    gate.entered.countDown()
                    assertTrue(gate.release.await(5, TimeUnit.SECONDS))
                }
                return true
            }
        }
    }
}

private fun selectorCommand(revision: Long, group: String, member: String, close: Boolean = false): SetSelectorGroupSelectionRequest =
    SetSelectorGroupSelectionRequest.newBuilder()
        .setProfileId(CUSTODY_PROFILE)
        .setExpectedControlRevision(revision)
        .setCloseExistingConnections(close)
        .setSelect(SelectGroupMember.newBuilder().setGroupName(group).setMemberName(member))
        .build()

private fun awaitConfigurationCondition(predicate: () -> Boolean) {
    val deadline = System.nanoTime() + TimeUnit.SECONDS.toNanos(5)
    while (!predicate() && System.nanoTime() < deadline) Thread.yield()
    assertTrue("configuration revocation fixture did not settle", predicate())
}
