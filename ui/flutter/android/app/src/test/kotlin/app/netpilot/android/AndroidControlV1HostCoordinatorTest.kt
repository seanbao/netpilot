package app.netpilot.android

import app.netpilot.contract.v1.CancelDisposition
import app.netpilot.contract.v1.CancelRequest
import app.netpilot.contract.v1.ErrorCode
import app.netpilot.contract.v1.ExecuteRequest
import app.netpilot.contract.v1.HostSnapshotRequest
import app.netpilot.contract.v1.LoadUiPreferencesRequest
import app.netpilot.contract.v1.NegotiateRequest
import app.netpilot.contract.v1.Operation
import app.netpilot.contract.v1.Platform
import app.netpilot.contract.v1.RequestEnvelope
import app.netpilot.contract.v1.ResponseEnvelope
import app.netpilot.contract.v1.SchemaMetadata
import app.netpilot.contract.v1.TraceContext
import java.util.concurrent.CompletableFuture
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicInteger
import java.util.concurrent.atomic.AtomicLong
import java.util.concurrent.atomic.AtomicReference
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidControlV1HostCoordinatorTest {
    @Test
    fun `the next authority read is admitted as soon as the previous reply is visible`() {
        val coordinator = AndroidControlV1HostCoordinator(dispatcher(::preferences), nowMs = { NOW })
        fun snapshot(id: String) = envelope(id, NOW + 5_000)
            .setExecute(ExecuteRequest.newBuilder().setGetHostSnapshot(HostSnapshotRequest.getDefaultInstance()))
            .build().toByteArray()
        // Delay retirement bookkeeping until the caller has observed the first reply and
        // submitted its next fresh OP219. The provider and the reply owner can both run.
        val lock = coordinator.javaClass.getDeclaredField("lifecycleLock").apply { isAccessible = true }
        try {
            val next = synchronized(lock.get(coordinator)) {
                val first = submit(coordinator, snapshot("previous-snapshot"))
                assertEquals(AndroidControlV1Admission.ACCEPTED, first.admission)
                assertEquals("previous-snapshot", first.response.get(2, TimeUnit.SECONDS).requestId)
                submit(coordinator, snapshot("next-snapshot")).also {
                    assertEquals(AndroidControlV1Admission.ACCEPTED, it.admission)
                }
            }
            assertEquals("next-snapshot", next.response.get(2, TimeUnit.SECONDS).requestId)
        } finally {
            coordinator.close()
            assertTrue(coordinator.awaitTermination(2_000))
        }
    }

    @Test
    fun `deadline keeps admitted trace after raw bytes have been scrubbed`() {
        val loaderStarted = CountDownLatch(1)
        val releaseLoader = CountDownLatch(1)
        val owned = AtomicReference<ByteArray>()
        val trace = TraceContext.newBuilder().setTraceparent("00-${"a".repeat(32)}-${"b".repeat(16)}-01").build()
        val coordinator = AndroidControlV1HostCoordinator(
            nowMs = { NOW },
            deferredDispatcherLoader = {
                loaderStarted.countDown()
                awaitIgnoringInterrupts(releaseLoader)
                dispatcher(::preferences)
            },
            requestCopy = { bytes -> bytes.copyOf().also(owned::set) },
        )
        try {
            val request = envelope("admitted-trace", NOW + 500).setTraceContext(trace).build().toByteArray()
            val result = submit(coordinator, request)
            assertEquals(AndroidControlV1Admission.ACCEPTED, result.admission)
            assertTrue(loaderStarted.await(1, TimeUnit.SECONDS))
            assertTrue(requireNotNull(owned.get()).all { it == 0.toByte() })
            request.fill(0)

            val response = result.response.get(2, TimeUnit.SECONDS)
            assertEquals("admitted-trace", response.requestId)
            assertEquals(trace, response.traceContext)
            assertError(response, ErrorCode.ERROR_CODE_DEADLINE_EXCEEDED)
        } finally {
            releaseLoader.countDown()
            coordinator.close()
        }
        assertTrue(coordinator.awaitTermination(2_000L))
    }

    @Test
    fun `blocked Flutter reply cannot stall deadline delivery or coordinator close`() {
        val providerCalls = AtomicInteger(0)
        val secondProviderStarted = CountDownLatch(1)
        val releaseSecondProvider = CountDownLatch(1)
        val blockedReplyStarted = CountDownLatch(1)
        val releaseBlockedReply = CountDownLatch(1)
        val blockedReplyCount = AtomicInteger(0)
        val blockedReplyThread = AtomicReference<String>()
        val dispatcher = dispatcher {
            if (providerCalls.incrementAndGet() == 2) {
                secondProviderStarted.countDown()
                awaitIgnoringInterrupts(releaseSecondProvider)
            }
            preferences()
        }
        val coordinator = AndroidControlV1HostCoordinator(
            dispatcher,
            nowMs = { NOW },
            replyStartGraceMs = 20L,
            replyRunningTimeoutMs = 30L,
        )
        var replies: ManualReplyFixture? = null
        var primaryFailure: Throwable? = null
        try {
            replies = installManualReplyOwner(coordinator, startGraceMs = 20L, runningTimeoutMs = 30L)
            negotiate(coordinator)

            val firstAdmission = coordinator.submit(
                executeRequest("blocked-flutter-reply", NOW + 500L),
            ) { bytes ->
                blockedReplyCount.incrementAndGet()
                blockedReplyThread.set(Thread.currentThread().name)
                ResponseEnvelope.parseFrom(bytes)
                blockedReplyStarted.countDown()
                awaitIgnoringInterrupts(releaseBlockedReply)
            }
            assertEquals(AndroidControlV1Admission.ACCEPTED, firstAdmission)
            assertTrue(blockedReplyStarted.await(1, TimeUnit.SECONDS))

            val deadlineReplyThread = AtomicReference<String>()
            val deadline = submit(
                coordinator,
                executeRequest("deadline-behind-blocked-reply", NOW + 100L),
                replyThread = deadlineReplyThread,
            )
            assertTrue(secondProviderStarted.await(1, TimeUnit.SECONDS))

            // The handshake and the actual blocked callback have entered before the
            // same 30ms running deadline fires. Keep the real bounded reply executor.
            assertEquals(2L, replies.owner.snapshot().running?.requestNumber)
            replies.deadlines.fireRunningTimeout(30L)
            assertError(
                deadline.response.get(1, TimeUnit.SECONDS),
                ErrorCode.ERROR_CODE_DEADLINE_EXCEEDED,
            )
            assertEquals(1L, replies.owner.snapshot().runningTimeoutCount)
            assertEquals(1L, replies.owner.snapshot().laneRotationCount)
            assertEquals("netpilot-control-v1-reply", blockedReplyThread.get())
            assertEquals("netpilot-control-v1-reply", deadlineReplyThread.get())

            val closeStarted = System.nanoTime()
            coordinator.close()
            val closeElapsedMs = TimeUnit.NANOSECONDS.toMillis(System.nanoTime() - closeStarted)
            assertTrue("coordinator close blocked for ${closeElapsedMs}ms", closeElapsedMs < 300L)
            assertEquals(1, blockedReplyCount.get())
        } catch (error: Throwable) {
            primaryFailure = error
            throw error
        } finally {
            closeCoordinatorPreservingFailure(coordinator, primaryFailure, replies?.owner) {
                releaseSecondProvider.countDown()
                releaseBlockedReply.countDown()
            }
        }
        assertEquals(1, blockedReplyCount.get())
        assertEquals(1L, requireNotNull(replies).owner.snapshot().lateCompletionCount)
    }

    @Test
    fun `blocked provider times out bounds admission and preserves late journal completion`() {
        val ownedRequests = ConcurrentHashMap<String, ByteArray>()
        val providerStarted = CountDownLatch(1)
        val releaseProvider = CountDownLatch(1)
        val providerCalls = AtomicInteger(0)
        val dispatcher = dispatcher {
            if (providerCalls.incrementAndGet() == 1) {
                providerStarted.countDown()
                releaseProvider.await()
            }
            preferences()
        }
        val coordinator = AndroidControlV1HostCoordinator(
            dispatcher,
            nowMs = { NOW },
            requestCopy = { bytes ->
                bytes.copyOf().also { copy ->
                    ownedRequests[RequestEnvelope.parseFrom(copy).requestId] = copy
                }
            },
        )
        val firstReplies = AtomicInteger(0)
        val firstReplyThread = AtomicReference<String>()
        val queuedReplies = List(9) { AtomicInteger(0) }
        var primaryFailure: Throwable? = null
        try {
            negotiate(coordinator)
            val first = submit(
                coordinator,
                executeRequest("blocked-1", NOW + 250),
                firstReplies,
                firstReplyThread,
            )
            assertTrue(providerStarted.await(1, TimeUnit.SECONDS))
            val queued = queuedReplies.mapIndexed { index, replies ->
                submit(
                    coordinator,
                    executeRequest("queued-${index + 2}", NOW + 350),
                    replies,
                )
            }
            val fastQuery = submit(
                coordinator,
                cancelRequest("cancel-while-blocked", "blocked-1", NOW + 5_000),
            )
            val fastQueryResponse = fastQuery.response.get(1, TimeUnit.SECONDS)
            assertEquals(ResponseEnvelope.ResponseCase.CANCEL, fastQueryResponse.responseCase)
            assertEquals(
                CancelDisposition.CANCEL_DISPOSITION_NOT_CANCELLABLE,
                fastQueryResponse.cancel.disposition,
            )

            val capacity = submit(
                coordinator,
                executeRequest("capacity-11", NOW + 5_000),
            )
            assertError(capacity.response.get(1, TimeUnit.SECONDS), ErrorCode.ERROR_CODE_UNAVAILABLE)
            assertEquals(AndroidControlV1Admission.REJECTED_CAPACITY, capacity.admission)
            assertError(first.response.get(2, TimeUnit.SECONDS), ErrorCode.ERROR_CODE_DEADLINE_EXCEEDED)
            assertTrue(awaitBytesCleared(requireNotNull(ownedRequests["blocked-1"])))
            queued.forEachIndexed { index, submission ->
                assertEquals(AndroidControlV1Admission.ACCEPTED, submission.admission)
                val response = submission.response.get(2, TimeUnit.SECONDS)
                assertEquals("queued-${index + 2}", response.requestId)
                // Recovery has only the original 350-250ms scheduling window.
                // A timely result or this exact request's deadline is valid; an
                // unrelated error, missing reply or unfinished journal is not.
                if (response.responseCase == ResponseEnvelope.ResponseCase.EXECUTE) {
                    assertTrue(response.execute.hasLoadUiPreferences())
                } else {
                    assertError(response, ErrorCode.ERROR_CODE_DEADLINE_EXCEEDED)
                }
            }
            assertEquals(1, firstReplies.get())
            queuedReplies.forEach { replies -> assertEquals(1, replies.get()) }
            assertEquals("netpilot-control-v1-reply", firstReplyThread.get())
            releaseProvider.countDown()
            for (requestID in listOf("blocked-1") + (2..10).map { "queued-$it" }) {
                assertEquals(
                    CancelDisposition.CANCEL_DISPOSITION_ALREADY_COMPLETED,
                    awaitCancelDisposition(coordinator, requestID),
                )
                assertTrue(awaitBytesCleared(requireNotNull(ownedRequests[requestID])))
            }
            assertEquals(10, providerCalls.get())
            assertEquals(1, firstReplies.get())
            queuedReplies.forEach { replies -> assertEquals(1, replies.get()) }
        } catch (error: Throwable) {
            primaryFailure = error
            throw error
        } finally {
            closeCoordinatorPreservingFailure(coordinator, primaryFailure) {
                releaseProvider.countDown()
            }
        }
    }

    @Test
    fun `one permanently blocked provider is retired and later provider work recovers`() {
        val firstStarted = CountDownLatch(1)
        val releaseFirst = CountDownLatch(1)
        val calls = AtomicInteger(0)
        val dispatcher = dispatcher {
            if (calls.incrementAndGet() == 1) {
                firstStarted.countDown()
                awaitIgnoringInterrupts(releaseFirst)
            }
            preferences()
        }
        val coordinator = AndroidControlV1HostCoordinator(dispatcher, nowMs = { NOW })
        negotiate(coordinator)

        val blocked = submit(
            coordinator,
            executeRequest("permanent-first", NOW + 250),
        )
        assertTrue(firstStarted.await(1, TimeUnit.SECONDS))
        assertError(blocked.response.get(2, TimeUnit.SECONDS), ErrorCode.ERROR_CODE_DEADLINE_EXCEEDED)

        try {
            val recovered = submit(
                coordinator,
                executeRequest("replacement-second", NOW + 5_000),
            )
            assertEquals(AndroidControlV1Admission.ACCEPTED, recovered.admission)
            val response = recovered.response.get(1, TimeUnit.SECONDS)
            assertEquals(
                "replacement provider response=$response",
                ResponseEnvelope.ResponseCase.EXECUTE,
                response.responseCase,
            )
            assertEquals(2, calls.get())
        } finally {
            releaseFirst.countDown()
        }
        assertEquals(
            CancelDisposition.CANCEL_DISPOSITION_ALREADY_COMPLETED,
            awaitCancelDisposition(coordinator, "permanent-first"),
        )
        coordinator.close()
    }

    @Test
    fun `activity close retires a blocked provider and recreated host recovers immediately`() {
        assertTrue(awaitProcessExecutionThreadsAtMost(1))
        val firstStarted = CountDownLatch(1)
        val firstFinished = CountDownLatch(1)
        val releaseFirst = CountDownLatch(1)
        val calls = AtomicInteger(0)
        val loadPreferences = {
            if (calls.incrementAndGet() == 1) {
                firstStarted.countDown()
                awaitIgnoringInterrupts(releaseFirst)
                firstFinished.countDown()
            }
            preferences()
        }
        val detached = AndroidControlV1HostCoordinator(dispatcher(loadPreferences), nowMs = { NOW })
        var recreated: AndroidControlV1HostCoordinator? = null
        val detachedReplies = AtomicInteger(0)

        try {
            negotiate(detached)
            val blocked = submit(
                detached,
                executeRequest("activity-before-recreate", NOW + 5_000),
                detachedReplies,
            )
            assertTrue(firstStarted.await(1, TimeUnit.SECONDS))

            detached.close()
            assertError(blocked.response.get(1, TimeUnit.SECONDS), ErrorCode.ERROR_CODE_UNAVAILABLE)
            assertEquals(1, detachedReplies.get())

            recreated = AndroidControlV1HostCoordinator(dispatcher(loadPreferences), nowMs = { NOW })
            negotiate(recreated)
            val recovered = submit(
                recreated,
                executeRequest("activity-after-recreate", NOW + 5_000),
            )
            assertEquals(AndroidControlV1Admission.ACCEPTED, recovered.admission)
            assertEquals(
                ResponseEnvelope.ResponseCase.EXECUTE,
                recovered.response.get(1, TimeUnit.SECONDS).responseCase,
            )
            assertEquals(2, calls.get())
            assertEquals(2, processExecutionThreadCount())

            releaseFirst.countDown()
            assertTrue(firstFinished.await(1, TimeUnit.SECONDS))
            assertTrue(detached.awaitTermination(2_000))
            assertEquals(1, detachedReplies.get())
        } finally {
            releaseFirst.countDown()
            detached.close()
            recreated?.close()
            firstFinished.await(1, TimeUnit.SECONDS)
        }
        assertTrue(awaitProcessExecutionThreadsAtMost(1))
    }

    @Test
    fun `second permanent stall fails fast without growing threads and capacity recovers`() {
        assertTrue(awaitProcessExecutionThreadsAtMost(1))
        val firstStarted = CountDownLatch(1)
        val secondStarted = CountDownLatch(1)
        val firstFinished = CountDownLatch(1)
        val secondFinished = CountDownLatch(1)
        val releaseFirst = CountDownLatch(1)
        val releaseSecond = CountDownLatch(1)
        val calls = AtomicInteger(0)
        val loadPreferences = {
            when (calls.incrementAndGet()) {
                1 -> {
                    firstStarted.countDown()
                    awaitIgnoringInterrupts(releaseFirst)
                    firstFinished.countDown()
                }
                2 -> {
                    secondStarted.countDown()
                    awaitIgnoringInterrupts(releaseSecond)
                    secondFinished.countDown()
                }
            }
            preferences()
        }
        val firstHost = AndroidControlV1HostCoordinator(dispatcher(loadPreferences), nowMs = { NOW })
        var secondHost: AndroidControlV1HostCoordinator? = null
        var recoveredHost: AndroidControlV1HostCoordinator? = null
        val firstReplies = AtomicInteger(0)
        val secondReplies = AtomicInteger(0)

        try {
            negotiate(firstHost)
            val first = submit(
                firstHost,
                executeRequest("first-permanent-stall", NOW + 5_000),
                firstReplies,
            )
            assertTrue(firstStarted.await(1, TimeUnit.SECONDS))
            firstHost.close()
            assertError(first.response.get(1, TimeUnit.SECONDS), ErrorCode.ERROR_CODE_UNAVAILABLE)

            secondHost = AndroidControlV1HostCoordinator(dispatcher(loadPreferences), nowMs = { NOW })
            negotiate(secondHost)
            val second = submit(
                secondHost,
                executeRequest("second-permanent-stall", NOW + 5_000),
                secondReplies,
            )
            assertTrue(secondStarted.await(1, TimeUnit.SECONDS))
            secondHost.close()
            assertError(second.response.get(1, TimeUnit.SECONDS), ErrorCode.ERROR_CODE_UNAVAILABLE)
            assertEquals(2, processExecutionThreadCount())

            recoveredHost = AndroidControlV1HostCoordinator(dispatcher(loadPreferences), nowMs = { NOW })
            negotiate(recoveredHost)
            repeat(16) { attempt ->
                val rejected = submit(
                    recoveredHost,
                    executeRequest("bounded-rejection-$attempt", NOW + 5_000),
                )
                assertEquals(AndroidControlV1Admission.REJECTED_CAPACITY, rejected.admission)
                assertError(
                    rejected.response.get(1, TimeUnit.SECONDS),
                    ErrorCode.ERROR_CODE_UNAVAILABLE,
                )
                assertTrue(processExecutionThreadCount() <= 2)
            }
            assertEquals(2, calls.get())

            // Once the second call returns, the current lane is reusable even while the first
            // retired call is still blocked. Recovery does not require creating a third thread.
            releaseSecond.countDown()
            assertTrue(secondFinished.await(1, TimeUnit.SECONDS))
            assertTrue(secondHost.awaitTermination(2_000))
            val recoveredWhileFirstStillBlocked = submit(
                recoveredHost,
                executeRequest("capacity-recovered", NOW + 5_000),
            )
            assertEquals(AndroidControlV1Admission.ACCEPTED, recoveredWhileFirstStillBlocked.admission)
            assertEquals(
                ResponseEnvelope.ResponseCase.EXECUTE,
                recoveredWhileFirstStillBlocked.response.get(1, TimeUnit.SECONDS).responseCase,
            )
            assertEquals(3, calls.get())
            assertTrue(processExecutionThreadCount() <= 2)

            releaseFirst.countDown()
            assertTrue(firstFinished.await(1, TimeUnit.SECONDS))
            assertTrue(firstHost.awaitTermination(2_000))
            val afterRetiredLaneExit = submit(
                recoveredHost,
                executeRequest("after-retired-lane-exit", NOW + 5_000),
            )
            assertEquals(AndroidControlV1Admission.ACCEPTED, afterRetiredLaneExit.admission)
            assertEquals(
                ResponseEnvelope.ResponseCase.EXECUTE,
                afterRetiredLaneExit.response.get(1, TimeUnit.SECONDS).responseCase,
            )
            assertEquals(4, calls.get())
            assertEquals(1, firstReplies.get())
            assertEquals(1, secondReplies.get())
        } finally {
            releaseSecond.countDown()
            releaseFirst.countDown()
            firstHost.close()
            secondHost?.close()
            recoveredHost?.close()
            secondFinished.await(1, TimeUnit.SECONDS)
            firstFinished.await(1, TimeUnit.SECONDS)
        }
        assertTrue(awaitProcessExecutionThreadsAtMost(1))
    }

    @Test
    fun `normal startup provider burst is admitted and completed on the serial lane`() {
        val calls = AtomicInteger(0)
        val dispatcher = dispatcher {
            calls.incrementAndGet()
            preferences()
        }
        val coordinator = AndroidControlV1HostCoordinator(dispatcher, nowMs = { NOW })
        negotiate(coordinator)

        val submissions = List(5) { index ->
            submit(
                coordinator,
                executeRequest("startup-${index + 1}", NOW + 5_000),
            )
        }

        submissions.forEach { submission ->
            assertEquals(AndroidControlV1Admission.ACCEPTED, submission.admission)
            val response = submission.response.get(2, TimeUnit.SECONDS)
            assertEquals(ResponseEnvelope.ResponseCase.EXECUTE, response.responseCase)
        }
        assertEquals(5, calls.get())
        coordinator.close()
    }

    @Test
    fun `deferred bootstrap retries after failure loads on coordinator lane and caches success`() {
        val loads = AtomicInteger(0)
        val loaderThreads = mutableListOf<String>()
        val reportedFailures = mutableListOf<String>()
        val coordinator = AndroidControlV1HostCoordinator(
            nowMs = { NOW },
            deferredDispatcherLoader = {
                synchronized(loaderThreads) { loaderThreads += Thread.currentThread().name }
                if (loads.incrementAndGet() == 1) error("bootstrap unavailable")
                dispatcher(::preferences)
            },
            bootstrapFailureReporter = { failure ->
                synchronized(reportedFailures) {
                    reportedFailures += failure.message.orEmpty()
                }
            },
        )

        val first = submit(
            coordinator,
            envelope("deferred-first", NOW + 5_000)
                .setNegotiate(
                    NegotiateRequest.newBuilder()
                        .addSupportedProtocolVersions(1)
                        .setSchemaFingerprint(SchemaMetadata.SCHEMA_FINGERPRINT)
                        .setClientName("deferred-test")
                        .setClientVersion("1")
                        .setPlatform(Platform.PLATFORM_ANDROID),
                )
                .build()
                .toByteArray(),
        )
        assertError(first.response.get(1, TimeUnit.SECONDS), ErrorCode.ERROR_CODE_UNAVAILABLE)

        negotiate(coordinator)
        val cached = submit(
            coordinator,
            executeRequest("deferred-cached", NOW + 5_000),
        ).response.get(1, TimeUnit.SECONDS)

        assertEquals(ResponseEnvelope.ResponseCase.EXECUTE, cached.responseCase)
        assertEquals(2, loads.get())
        assertEquals(listOf("bootstrap unavailable"), reportedFailures)
        assertTrue(loaderThreads.all { it.startsWith("netpilot-control-v1-") })
        assertTrue(loaderThreads.none { it == Thread.currentThread().name })
        coordinator.close()
    }

    @Test
    fun `enqueue rejection preserves correlation and clears every owned request copy`() {
        val loaderStarted = CountDownLatch(1)
        val releaseLoader = CountDownLatch(1)
        val ownedRequests = ConcurrentHashMap<String, ByteArray>()
        val coordinator = AndroidControlV1HostCoordinator(
            nowMs = { NOW },
            fastQueueCapacity = 1,
            maxAdmittedRequests = 4,
            deferredDispatcherLoader = {
                loaderStarted.countDown()
                releaseLoader.await()
                dispatcher(::preferences)
            },
            requestCopy = { bytes ->
                bytes.copyOf().also { copy ->
                    ownedRequests[RequestEnvelope.parseFrom(copy).requestId] = copy
                }
            },
        )
        fun negotiation(requestID: String): ByteArray = envelope(requestID, NOW + 5_000)
            .setNegotiate(
                NegotiateRequest.newBuilder()
                    .addSupportedProtocolVersions(1)
                    .setSchemaFingerprint(SchemaMetadata.SCHEMA_FINGERPRINT)
                    .setClientName("enqueue-rejection-test")
                    .setClientVersion("1")
                    .setPlatform(Platform.PLATFORM_ANDROID),
            )
            .build()
            .toByteArray()

        val running = submit(coordinator, negotiation("enqueue-running"))
        assertTrue(loaderStarted.await(1, TimeUnit.SECONDS))
        val queued = submit(coordinator, negotiation("enqueue-queued"))
        val rejected = submit(coordinator, negotiation("enqueue-rejected"))
        try {
            assertEquals(AndroidControlV1Admission.REJECTED_CAPACITY, rejected.admission)
            val response = rejected.response.get(1, TimeUnit.SECONDS)
            assertEquals("enqueue-rejected", response.requestId)
            assertError(response, ErrorCode.ERROR_CODE_UNAVAILABLE)
            assertTrue(awaitBytesCleared(requireNotNull(ownedRequests["enqueue-rejected"])))
        } finally {
            releaseLoader.countDown()
        }
        running.response.get(2, TimeUnit.SECONDS)
        queued.response.get(2, TimeUnit.SECONDS)
        coordinator.close()
    }

    @Test
    fun `closed admission is rejected without reviving detached reply owner or deferred loader`() {
        val loads = AtomicInteger(0)
        val coordinator = AndroidControlV1HostCoordinator(
            nowMs = { NOW },
            deferredDispatcherLoader = {
                loads.incrementAndGet()
                dispatcher(::preferences)
            },
        )

        coordinator.close()
        val afterClose = submit(
            coordinator,
            executeRequest("closed-deferred", NOW + 5_000),
        )

        assertEquals(AndroidControlV1Admission.REJECTED_CLOSED, afterClose.admission)
        assertFalse(afterClose.response.isDone)
        assertEquals(0, loads.get())
    }

    @Test
    fun `close replies to admitted work rejects later work and terminates owned lanes`() {
        val ownedRequests = ConcurrentHashMap<String, ByteArray>()
        val providerStarted = CountDownLatch(1)
        val releaseProvider = CountDownLatch(1)
        val dispatcher = dispatcher {
            providerStarted.countDown()
            awaitIgnoringInterrupts(releaseProvider)
            preferences()
        }
        val coordinator = AndroidControlV1HostCoordinator(
            dispatcher,
            nowMs = { NOW },
            requestCopy = { bytes ->
                bytes.copyOf().also { copy ->
                    ownedRequests[RequestEnvelope.parseFrom(copy).requestId] = copy
                }
            },
        )
        negotiate(coordinator)

        val replyCount = AtomicInteger(0)
        val blocked = submit(
            coordinator,
            executeRequest("close-blocked", NOW + 5_000),
            replyCount,
        )
        assertTrue(providerStarted.await(1, TimeUnit.SECONDS))

        try {
            coordinator.close()
            val closedResponse = blocked.response.get(1, TimeUnit.SECONDS)
            assertError(closedResponse, ErrorCode.ERROR_CODE_UNAVAILABLE)
            assertEquals("close-blocked", closedResponse.requestId)
            assertTrue(awaitBytesCleared(requireNotNull(ownedRequests["close-blocked"])))
            assertEquals(1, replyCount.get())

            val afterClose = submit(
                coordinator,
                executeRequest("after-close", NOW + 5_000),
            )
            assertEquals(AndroidControlV1Admission.REJECTED_CLOSED, afterClose.admission)
            assertFalse(afterClose.response.isDone)
            assertTrue(awaitBytesCleared(requireNotNull(ownedRequests["after-close"])))
        } finally {
            releaseProvider.countDown()
        }
        assertTrue(coordinator.awaitTermination(2_000))
        assertEquals(1, replyCount.get())
        coordinator.close()
    }

    private data class ManualReplyFixture(
        val owner: AndroidControlV1ReplyOwner,
        val deadlines: ManualReplyDeadlines,
    )

    /** Replace only a fresh test coordinator's owner; production wiring and budgets stay intact. */
    private fun installManualReplyOwner(
        coordinator: AndroidControlV1HostCoordinator,
        startGraceMs: Long,
        runningTimeoutMs: Long,
    ): ManualReplyFixture {
        val coordinatorClass = AndroidControlV1HostCoordinator::class.java
        val next = coordinatorClass.getDeclaredField("nextRequest").apply { isAccessible = true }
        check(next.type == AtomicLong::class.java)
        check((next.get(coordinator) as AtomicLong).get() == 0L) { "reply fixture requires no submissions" }
        val pending = coordinatorClass.getDeclaredField("pending").apply { isAccessible = true }
        check(Map::class.java.isAssignableFrom(pending.type))
        check((pending.get(coordinator) as Map<*, *>).isEmpty())
        val field = coordinatorClass.getDeclaredField("replyOwner").apply { isAccessible = true }
        check(field.type == AndroidControlV1ReplyOwner::class.java)
        val original = field.get(coordinator) as AndroidControlV1ReplyOwner
        val before = original.snapshot()
        check(before.state == AndroidControlV1ReplyOwnerState.Open && before.activeCount == 0 &&
            before.acceptedCount == 0L && before.rejectedCount == 0L && before.running == null &&
            before.lastTerminal == null && before.lastLateCompletion == null)
        val capacityField = AndroidControlV1ReplyOwner::class.java.getDeclaredField("capacity")
            .apply { isAccessible = true }
        check(capacityField.type == Int::class.javaPrimitiveType)
        val capacity = capacityField.getInt(original)
        original.seal()
        check(original.awaitTermination(1_000L)) { "unused original reply owner did not terminate" }

        val elapsed = AtomicLong(1_000L)
        val deadlines = ManualReplyDeadlines(elapsed)
        val owner = AndroidControlV1ReplyOwner(
            capacity = capacity,
            startGraceMs = startGraceMs,
            runningTimeoutMs = runningTimeoutMs,
            elapsedMs = elapsed::get,
            execution = AndroidControlV1ReplyBoundedExecutionPort(capacity),
            deadlines = deadlines,
        )
        try {
            field.set(coordinator, owner)
            check(field.get(coordinator) === owner)
            return ManualReplyFixture(owner, deadlines)
        } catch (error: Throwable) {
            runCatching {
                owner.seal()
                check(owner.awaitTermination(1_000L))
            }
                .exceptionOrNull()?.let(error::addSuppressed)
            throw error
        }
    }

    private class ManualReplyDeadlines(private val elapsed: AtomicLong) : AndroidControlV1ReplyDeadlinePort {
        private val tasks = mutableListOf<ManualReplyDeadline>()
        private var closed = false

        override fun schedule(delayMs: Long, action: () -> Unit): AndroidBoundedDeadlineHandle? =
            synchronized(tasks) {
                if (closed) null else ManualReplyDeadline(delayMs, elapsed.get() + delayMs, action)
                    .also(tasks::add)
            }

        fun fireRunningTimeout(delayMs: Long) {
            val task = synchronized(tasks) { tasks.single { it.delayMs == delayMs && it.isActive } }
            elapsed.updateAndGet { current -> maxOf(current, task.dueElapsedMs) }
            task.fire()
        }

        override fun shutdownNow() {
            val pending = synchronized(tasks) { closed = true; tasks.toList() }
            pending.forEach { it.cancelAndAwait(0) }
        }

        override fun awaitTermination(timeoutMs: Long): Boolean =
            synchronized(tasks) { closed && tasks.all { it.finished.count == 0L } }
    }

    private class ManualReplyDeadline(
        val delayMs: Long,
        val dueElapsedMs: Long,
        private val action: () -> Unit,
    ) : AndroidBoundedDeadlineHandle {
        private val lock = Any()
        private var started = false
        private var cancelled = false
        private var runner: Thread? = null
        val finished = CountDownLatch(1)
        val isActive: Boolean get() = synchronized(lock) { !started && !cancelled }

        fun fire() {
            synchronized(lock) {
                check(!started && !cancelled) { "reply deadline is no longer active" }
                started = true
                runner = Thread.currentThread()
            }
            try {
                action()
            } finally {
                synchronized(lock) { runner = null }
                finished.countDown()
            }
        }

        override fun cancelAndAwait(timeoutMs: Long): Boolean {
            val sameThread = synchronized(lock) {
                cancelled = true
                if (!started) finished.countDown()
                runner === Thread.currentThread()
            }
            return sameThread || finished.await(timeoutMs, TimeUnit.MILLISECONDS)
        }
    }

    private fun closeCoordinatorPreservingFailure(
        coordinator: AndroidControlV1HostCoordinator,
        primaryFailure: Throwable?,
        replyOwner: AndroidControlV1ReplyOwner? = null,
        release: () -> Unit,
    ) {
        var cleanupFailure: Throwable? = null
        fun attempt(action: () -> Unit) {
            try {
                action()
            } catch (error: Throwable) {
                if (cleanupFailure == null) cleanupFailure = error else cleanupFailure!!.addSuppressed(error)
            }
        }
        val deadline = System.nanoTime() + TimeUnit.MILLISECONDS.toNanos(2_000L)
        fun remaining() = TimeUnit.NANOSECONDS.toMillis((deadline - System.nanoTime()).coerceAtLeast(0L))
        attempt(release)
        attempt(coordinator::close)
        attempt { replyOwner?.seal() }
        attempt { assertTrue("coordinator did not terminate", coordinator.awaitTermination(remaining())) }
        attempt { replyOwner?.let { assertTrue("test reply owner did not terminate", it.awaitTermination(remaining())) } }
        cleanupFailure?.let { error ->
            if (primaryFailure != null) primaryFailure.addSuppressed(error) else throw error
        }
    }

    private fun negotiate(coordinator: AndroidControlV1HostCoordinator) {
        val request = envelope("host-negotiate", NOW + 5_000)
            .setNegotiate(
                NegotiateRequest.newBuilder()
                    .addSupportedProtocolVersions(1)
                    .setSchemaFingerprint(SchemaMetadata.SCHEMA_FINGERPRINT)
                    .setClientName("host-coordinator-test")
                    .setClientVersion("1")
                    .setPlatform(Platform.PLATFORM_ANDROID)
                    .addRequestedOperations(Operation.OPERATION_LOAD_UI_PREFERENCES),
            )
            .build()
            .toByteArray()
        val response = submit(coordinator, request).response.get(1, TimeUnit.SECONDS)
        assertEquals(ResponseEnvelope.ResponseCase.NEGOTIATE, response.responseCase)
    }

    private fun executeRequest(requestID: String, deadline: Long): ByteArray =
        envelope(requestID, deadline)
            .setExecute(
                ExecuteRequest.newBuilder()
                    .setLoadUiPreferences(LoadUiPreferencesRequest.getDefaultInstance()),
            )
            .build()
            .toByteArray()

    private fun cancelRequest(
        requestID: String,
        targetRequestID: String,
        deadline: Long,
    ): ByteArray = envelope(requestID, deadline)
        .setCancel(CancelRequest.newBuilder().setTargetRequestId(targetRequestID))
        .build()
        .toByteArray()

    private fun envelope(requestID: String, deadline: Long): RequestEnvelope.Builder =
        RequestEnvelope.newBuilder()
            .setProtocolVersion(1)
            .setSchemaFingerprint(SchemaMetadata.SCHEMA_FINGERPRINT)
            .setRequestId(requestID)
            .setDeadlineUnixMs(deadline)

    private fun submit(
        coordinator: AndroidControlV1HostCoordinator,
        request: ByteArray,
        replyCount: AtomicInteger = AtomicInteger(0),
        replyThread: AtomicReference<String>? = null,
    ): Submission {
        val response = CompletableFuture<ResponseEnvelope>()
        val admission = coordinator.submit(request) { bytes ->
            replyCount.incrementAndGet()
            replyThread?.set(Thread.currentThread().name)
            response.complete(ResponseEnvelope.parseFrom(bytes))
        }
        return Submission(admission, response)
    }

    private fun awaitBytesCleared(bytes: ByteArray): Boolean {
        val deadline = System.nanoTime() + TimeUnit.SECONDS.toNanos(1)
        while (System.nanoTime() < deadline) {
            if (bytes.all { it == 0.toByte() }) return true
            Thread.yield()
        }
        return bytes.all { it == 0.toByte() }
    }

    private fun awaitCancelDisposition(
        coordinator: AndroidControlV1HostCoordinator,
        targetRequestID: String,
    ): CancelDisposition {
        var last = CancelDisposition.CANCEL_DISPOSITION_UNSPECIFIED
        repeat(100) { attempt ->
            val response = submit(
                coordinator,
                cancelRequest("completion-query-$attempt", targetRequestID, NOW + 5_000),
            ).response.get(1, TimeUnit.SECONDS)
            if (response.responseCase == ResponseEnvelope.ResponseCase.CANCEL) {
                last = response.cancel.disposition
                if (last == CancelDisposition.CANCEL_DISPOSITION_ALREADY_COMPLETED) {
                    return last
                }
            }
            Thread.sleep(5)
        }
        error("dispatcher journal did not reach a completed state; last disposition=$last")
    }

    private fun dispatcher(loadPreferences: () -> Map<String, Any?>): AndroidControlV1Dispatcher =
        AndroidControlV1Dispatcher(
            providers = AndroidControlV1ReadProviders(
                uiPreferences = AndroidUiPreferencesProvider(loadPreferences),
                notificationPermission = AndroidNotificationPermissionStatusProvider {
                    mapOf("granted" to true, "required" to false, "requested" to false)
                },
                tunnelStatus = AndroidTunnelStatusProvider { error("unused") },
            ),
            hostInfo = AndroidControlV1HostInfo("android-test", "core-test", 11),
            nowMs = { NOW },
        )

    private fun assertError(response: ResponseEnvelope, code: ErrorCode) {
        assertEquals(ResponseEnvelope.ResponseCase.ERROR, response.responseCase)
        assertEquals(code, response.error.code)
    }

    private fun awaitIgnoringInterrupts(latch: CountDownLatch) {
        var interrupted = false
        while (true) {
            try {
                latch.await()
                break
            } catch (_: InterruptedException) {
                interrupted = true
            }
        }
        if (interrupted) {
            Thread.currentThread().interrupt()
        }
    }

    private fun awaitProcessExecutionThreadsAtMost(
        maximum: Int,
        timeoutMs: Long = 2_000,
    ): Boolean {
        val deadline = System.nanoTime() + TimeUnit.MILLISECONDS.toNanos(timeoutMs)
        while (System.nanoTime() < deadline) {
            if (processExecutionThreadCount() <= maximum) {
                return true
            }
            Thread.sleep(5)
        }
        return processExecutionThreadCount() <= maximum
    }

    private fun processExecutionThreadCount(): Int =
        Thread.getAllStackTraces().keys.count { thread ->
            thread.isAlive && thread.name == PROCESS_EXECUTION_THREAD_NAME
        }

    private fun preferences(): Map<String, Any?> =
        mapOf("language" to "en", "smart_routing" to true)

    private data class Submission(
        val admission: AndroidControlV1Admission,
        val response: CompletableFuture<ResponseEnvelope>,
    )

    private companion object {
        const val NOW = 1_735_689_600_000L
        const val PROCESS_EXECUTION_THREAD_NAME = "netpilot-control-v1-execution"
    }
}
