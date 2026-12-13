package app.netpilot.android

import java.io.File
import java.io.FileInputStream
import java.io.FileOutputStream
import java.io.InputStream
import java.io.InputStreamReader
import java.io.OutputStream
import java.nio.charset.CharacterCodingException
import java.nio.charset.CodingErrorAction
import java.security.MessageDigest
import java.security.SecureRandom
import java.util.concurrent.ArrayBlockingQueue
import java.util.concurrent.CountDownLatch
import java.util.concurrent.RejectedExecutionException
import java.util.concurrent.ScheduledThreadPoolExecutor
import java.util.concurrent.Semaphore
import java.util.concurrent.SynchronousQueue
import java.util.concurrent.ThreadPoolExecutor
import java.util.concurrent.TimeUnit
import java.util.concurrent.atomic.AtomicBoolean
import java.util.concurrent.atomic.AtomicLong
import java.util.concurrent.atomic.AtomicReference

/** Minimal framework surface required by the OP207/OP208/OP210/OP211 Activity launcher. */
internal interface AndroidActivityRequestFrameworkPort {
    val notificationPermissionRequired: Boolean

    fun hasNotificationPermission(): Boolean

    fun notificationPromptAnswered(): Boolean

    fun markNotificationPromptAnswered()

    fun requestNotificationPermission(requestCode: Int): Boolean

    fun shouldShowNotificationPermissionRationale(): Boolean

    fun launchSettings(destination: AndroidActivityBrokerSettingsDestination): Boolean

    fun launchDiagnosticsExport(
        fileName: String,
        mediaType: String,
        requestCode: Int,
    ): Boolean

    fun launchProfileFilePicker(requestCode: Int): Boolean
}

internal data class AndroidDiagnosticsExportDocumentWriteReceipt(
    /** Authoritative provider DISPLAY_NAME, not the manifest's suggested name. */
    val providerDisplayName: String,
)

internal class AndroidDiagnosticsExportDocumentReceiptException(
    message: String,
) : IllegalArgumentException(message)

internal fun interface AndroidDiagnosticsExportDocumentWriter {
    fun write(bytes: ByteArray): AndroidDiagnosticsExportDocumentWriteReceipt
}

/**
 * Resolves and validates the provider display name before writing the exact verified body.
 *
 * Both callbacks execute on the process-owned bounded writer lane, never in MainActivity's
 * Activity-result callback.
 */
internal class AndroidDiagnosticsExportStreamDocumentWriter(
    private val openDestination: () -> OutputStream?,
    private val queryDisplayName: () -> String?,
) : AndroidDiagnosticsExportDocumentWriter {
    override fun write(bytes: ByteArray): AndroidDiagnosticsExportDocumentWriteReceipt {
        val displayName = queryDisplayName()
            ?: throw IllegalStateException(
                "diagnostics export provider omitted its display name",
            )
        if (!AndroidDiagnosticsExportDocumentNamePolicy.accepts(displayName)) {
            throw AndroidDiagnosticsExportDocumentReceiptException(
                "diagnostics export provider returned an unsafe document name",
            )
        }
        openDestination()?.use { output ->
            output.write(bytes)
            output.flush()
        } ?: throw IllegalStateException(
            "failed to open diagnostics export destination",
        )
        return AndroidDiagnosticsExportDocumentWriteReceipt(displayName)
    }
}

/** Thin OP210 phase-two boundary; authoritative completion remains in the process-owned broker. */
internal class AndroidDiagnosticsExportIoCoordinator(
    private val owner: AndroidDiagnosticsExportAsyncOwner,
) {
    fun submit(
        claim: AndroidDiagnosticsExportWriteClaim,
        writer: AndroidDiagnosticsExportDocumentWriter,
    ): AndroidDiagnosticsExportAdmission = owner.admit(claim, writer)
}

internal fun interface AndroidProfileFileReadExecutor {
    fun execute(
        timeoutMs: Long,
        action: () -> Unit,
        commitTimeout: () -> Unit,
        onTimeout: () -> Unit,
    ): Boolean
}

internal fun interface AndroidProfileFileDocumentReader {
    fun read(): AndroidStagedProfileFileActivityResult
}

internal fun interface AndroidProfileFileReadCancellation {
    fun cancel()
}

/** The provider returned invalid file content before Core validation. */
internal class AndroidProfileFileSourceInvalidException(
    message: String,
    cause: Throwable? = null,
) : IllegalArgumentException(message, cause)

internal class AndroidProfileFilePermissionDeniedException :
    SecurityException("Android denied read access to the selected profile file")

private const val PROFILE_FILE_TOO_LARGE_MESSAGE =
    "selected profile file exceeds ${AndroidStagedProfileFileActivityResult.MAX_CONTENT_BYTES} byte transfer limit"

/** A file exceeds the shared transfer budget before Core receives its contents. */
internal class AndroidProfileFileTooLargeException : IllegalArgumentException(PROFILE_FILE_TOO_LARGE_MESSAGE)

internal fun interface AndroidProfileContentUploader {
    fun upload(staged: AndroidStagedProfileFileActivityResult): AndroidPickedProfileFileActivityResult

    /**
     * Reclaims a completed Core lease that lost the broker-settlement race.
     *
     * Once [upload] succeeds, either the broker publishes the lease to Flutter or this method owns
     * cleanup. Implementations must be idempotent.
     */
    fun release(uploaded: AndroidPickedProfileFileActivityResult) = Unit
}

/** Process-owned OP211 phase two; URI reading continues independently of Activity recreation. */
internal class AndroidProfileFileReadIoCoordinator(
    private val broker: AndroidActivityRequestBroker,
    private val executor: AndroidProfileFileReadExecutor,
    private val uploader: AndroidProfileContentUploader,
    private val clock: AndroidActivityRequestClock = AndroidActivityRequestClock { System.currentTimeMillis() },
    private val readTimeoutMs: Long = DEFAULT_READ_TIMEOUT_MS,
) {
    init {
        require(readTimeoutMs in 1..MAX_READ_TIMEOUT_MS) {
            "profile file read timeout is outside the bounded range"
        }
    }

    fun submit(
        claim: AndroidProfileFileReadClaim,
        reader: AndroidProfileFileDocumentReader,
        cancellation: AndroidProfileFileReadCancellation = AndroidProfileFileReadCancellation {},
    ): Boolean {
        val settled = AtomicBoolean(false)
        val released = AtomicBoolean(false)
        fun releaseReader() {
            if (released.compareAndSet(false, true)) {
                runCatching(cancellation::cancel)
            }
        }
        fun failureFor(error: Throwable): AndroidActivityRequestFailure = when (error) {
            is AndroidProfileFileTooLargeException -> TOO_LARGE_FAILURE
            is AndroidProfileFilePermissionDeniedException -> PERMISSION_DENIED_FAILURE
            is CharacterCodingException,
            is AndroidProfileFileSourceInvalidException,
            -> SOURCE_INVALID_FAILURE
            else -> READ_FAILURE
        }
        val remainingMs = claim.ref.expiresUnixMs - clock.nowUnixMs()
        if (remainingMs <= 0) {
            releaseReader()
            broker.failProfileFileRead(claim, READ_TIMEOUT_FAILURE)
            return true
        }
        val effectiveTimeoutMs = minOf(readTimeoutMs, remainingMs)
        val accepted = try {
            executor.execute(
                timeoutMs = effectiveTimeoutMs,
                action = {
                    try {
                        val staged = reader.read()
                        val result = uploader.upload(staged)
                        if (settled.compareAndSet(false, true)) {
                            val completion = broker.completeProfileFileRead(claim, result)
                            if (completion is AndroidActivityRequestCallbackResult.Rejected) {
                                runCatching { uploader.release(result) }
                            }
                        } else {
                            runCatching { uploader.release(result) }
                        }
                    } catch (error: Throwable) {
                        if (settled.compareAndSet(false, true)) {
                            broker.failProfileFileRead(claim, failureFor(error))
                        }
                    } finally {
                        releaseReader()
                    }
                },
                commitTimeout = {
                    if (settled.compareAndSet(false, true)) {
                        broker.failProfileFileRead(claim, READ_TIMEOUT_FAILURE)
                    }
                },
                onTimeout = ::releaseReader,
            )
        } catch (_: Throwable) {
            false
        }
        if (!accepted && settled.compareAndSet(false, true)) {
            releaseReader()
            broker.failProfileFileRead(claim, EXECUTOR_UNAVAILABLE_FAILURE)
        }
        return accepted
    }

    private companion object {
        const val DEFAULT_READ_TIMEOUT_MS = AndroidActivityRequestLimits.PROFILE_FILE_READ_TIMEOUT_MS
        const val MAX_READ_TIMEOUT_MS = AndroidActivityRequestLimits.MAX_PROFILE_FILE_READ_TIMEOUT_MS
        val TOO_LARGE_FAILURE = AndroidActivityRequestFailure(
            code = "PROFILE_FILE_TOO_LARGE",
            message = PROFILE_FILE_TOO_LARGE_MESSAGE,
            retryable = false,
        )
        val SOURCE_INVALID_FAILURE = AndroidActivityRequestFailure(
            code = "PROFILE_FILE_SOURCE_INVALID",
            message = "selected profile file is invalid",
            retryable = false,
        )
        val PERMISSION_DENIED_FAILURE = AndroidActivityRequestFailure(
            code = "PROFILE_FILE_PERMISSION_DENIED",
            message = "Android denied read access to the selected profile file",
            retryable = true,
        )
        val READ_FAILURE = AndroidActivityRequestFailure(
            code = "PROFILE_FILE_READ_FAILED",
            message = "profile file document read failed",
            retryable = true,
        )
        val READ_TIMEOUT_FAILURE = AndroidActivityRequestFailure(
            code = "PROFILE_FILE_READ_TIMEOUT",
            message = "profile file document read exceeded its bounded deadline",
            retryable = true,
        )
        val EXECUTOR_UNAVAILABLE_FAILURE = AndroidActivityRequestFailure(
            code = "PROFILE_FILE_READER_UNAVAILABLE",
            message = "profile file document reader rejected asynchronous work",
            retryable = true,
        )
    }
}

/**
 * A hard-capped reader pool with one deadline lane. One provider that ignores close/interruption may
 * consume one worker, but it cannot block the second worker or create unbounded replacement threads.
 */
internal class AndroidBoundedProfileFileReadExecutor(
    maxConcurrentReads: Int = DEFAULT_MAX_CONCURRENT_READS,
) : AndroidProfileFileReadExecutor, AutoCloseable {
    private val threadSequence = AtomicLong(0)
    private val workers = ThreadPoolExecutor(
        0,
        maxConcurrentReads,
        WORKER_KEEP_ALIVE_MS,
        TimeUnit.MILLISECONDS,
        SynchronousQueue<Runnable>(),
        { runnable ->
            Thread(
                runnable,
                "netpilot-profile-file-reader-${threadSequence.incrementAndGet()}",
            ).apply { isDaemon = true }
        },
        ThreadPoolExecutor.AbortPolicy(),
    )
    // Reserve cleanup capacity at admission. Even a provider that wedges both cancel and close
    // cannot grow a backlog or make a deadline run cleanup on the caller thread.
    private val slots = Semaphore(maxConcurrentReads)
    private val cleanup = ThreadPoolExecutor(
        maxConcurrentReads, maxConcurrentReads, WORKER_KEEP_ALIVE_MS, TimeUnit.MILLISECONDS,
        ArrayBlockingQueue(maxConcurrentReads),
        { runnable -> Thread(runnable, "netpilot-profile-file-cleanup").apply { isDaemon = true } },
    ).apply { allowCoreThreadTimeOut(true) }
    private val deadlines = ScheduledThreadPoolExecutor(1) { runnable ->
        Thread(runnable, "netpilot-profile-file-deadline").apply { isDaemon = true }
    }.apply {
        removeOnCancelPolicy = true
        setExecuteExistingDelayedTasksAfterShutdownPolicy(false)
    }

    init {
        require(maxConcurrentReads in 1..HARD_MAX_CONCURRENT_READS) {
            "profile file reader concurrency is outside the bounded range"
        }
    }

    override fun execute(
        timeoutMs: Long,
        action: () -> Unit,
        commitTimeout: () -> Unit,
        onTimeout: () -> Unit,
    ): Boolean {
        require(timeoutMs in 1..AndroidActivityRequestLimits.PROFILE_FILE_TTL_MS) {
            "profile file execution timeout is outside its request lifetime"
        }
        if (!slots.tryAcquire()) return false
        val finished = AtomicBoolean(false)
        val deadline = AtomicReference<java.util.concurrent.ScheduledFuture<*>?>()
        val future = try {
            workers.submit {
                try {
                    action()
                } finally {
                    if (finished.compareAndSet(false, true)) {
                        deadline.getAndSet(null)?.cancel(false)
                        slots.release()
                    }
                }
            }
        } catch (_: RejectedExecutionException) {
            slots.release()
            return false
        }
        fun expire() {
            if (!finished.compareAndSet(false, true)) return
            try {
                // Only publish the local terminal outcome here. Provider calls belong to cleanup.
                commitTimeout()
            } finally {
                future.cancel(true)
                try {
                    cleanup.execute {
                        try {
                            onTimeout()
                        } finally {
                            slots.release()
                        }
                    }
                } catch (_: RejectedExecutionException) {
                    // The executor was closed. No live executor rejects a reserved cleanup slot.
                    slots.release()
                }
            }
        }
        val scheduled = try {
            deadlines.schedule(::expire, timeoutMs, TimeUnit.MILLISECONDS)
        } catch (_: RejectedExecutionException) {
            expire()
            return true
        }
        deadline.set(scheduled)
        if (finished.get()) {
            deadline.getAndSet(null)?.cancel(false)
        }
        return true
    }

    override fun close() {
        deadlines.shutdownNow()
        workers.shutdownNow()
        cleanup.shutdownNow()
    }

    private companion object {
        const val DEFAULT_MAX_CONCURRENT_READS = 2
        const val HARD_MAX_CONCURRENT_READS = 2
        const val WORKER_KEEP_ALIVE_MS = 30L * 1_000
    }
}

/**
 * Bounded OP211 reader. Provider bytes are copied to an app-private file, fsynced, validated as
 * strict UTF-8, and atomically published before the OP125 uploader sees them.
 */
internal class AndroidProfileFileDocumentDecoder(
    private val stagingDirectory: File,
    private val bufferFactory: (Int) -> ByteArray = { size -> ByteArray(size) },
    private val nonce: () -> String = {
        ByteArray(16).let { bytes ->
            SecureRandom().nextBytes(bytes)
            try {
                bytes.toLowercaseHex()
            } finally {
                bytes.fill(0)
            }
        }
    },
) {
    private val canonicalStagingDirectory = stagingDirectory.canonicalFile

    init {
        require(stagingDirectory.isAbsolute) {
            "profile staging directory must be absolute"
        }
        require(canonicalStagingDirectory.isAbsolute) {
            "canonical profile staging directory must be absolute"
        }
    }

    fun decode(
        sourceName: String,
        input: InputStream,
    ): AndroidStagedProfileFileActivityResult {
        require(
            canonicalStagingDirectory.isDirectory || canonicalStagingDirectory.mkdirs(),
        ) {
            "profile staging directory is unavailable"
        }
        discardExpiredStagingFiles()
        val suffix = nonce()
        require(STAGING_NONCE.matches(suffix) && suffix != ZERO_NONCE) {
            "profile staging nonce is invalid"
        }
        val part = File(canonicalStagingDirectory, "profile-$suffix.part")
        val ready = File(canonicalStagingDirectory, "profile-$suffix.ready")
        require(!part.exists() && !ready.exists()) {
            "profile staging file already exists"
        }
        val buffer = bufferFactory(UPLOAD_CHUNK_BYTES)
        var published = false
        try {
            require(buffer.size == UPLOAD_CHUNK_BYTES) {
                "profile file decoder buffer has an invalid size"
            }
            val digest = MessageDigest.getInstance("SHA-256")
            var size = 0L
            FileOutputStream(part).use { output ->
                while (true) {
                    val read = input.read(buffer)
                    if (read < 0) break
                    val actualRead = if (read == 0) {
                        val single = input.read()
                        if (single < 0) break
                        buffer[0] = single.toByte()
                        1
                    } else {
                        read
                    }
                    size = Math.addExact(size, actualRead.toLong())
                    if (size > AndroidStagedProfileFileActivityResult.MAX_CONTENT_BYTES) {
                        throw AndroidProfileFileTooLargeException()
                    }
                    digest.update(buffer, 0, actualRead)
                    output.write(buffer, 0, actualRead)
                }
                if (size <= 0) {
                    throw AndroidProfileFileSourceInvalidException(
                        "selected profile file is empty",
                    )
                }
                output.flush()
                output.fd.sync()
            }
            validateStrictUtf8(part)
            require(part.renameTo(ready)) {
                "failed to publish profile staging file"
            }
            val hash = digest.digest()
            val result = AndroidStagedProfileFileActivityResult(
                sourceName = sourceName,
                stagedFile = ready,
                contentSizeBytes = size,
                contentSha256 = try {
                    "sha256:" + hash.toLowercaseHex()
                } finally {
                    hash.fill(0)
                },
            )
            published = true
            return result
        } finally {
            buffer.fill(0)
            runCatching { if (part.exists()) part.delete() }
            if (!published) {
                runCatching { if (ready.exists()) ready.delete() }
            }
        }
    }

    private fun validateStrictUtf8(file: File) {
        val decoder = Charsets.UTF_8.newDecoder()
            .onMalformedInput(CodingErrorAction.REPORT)
            .onUnmappableCharacter(CodingErrorAction.REPORT)
        val characters = CharArray(8 * 1_024)
        try {
            InputStreamReader(FileInputStream(file), decoder).use { reader ->
                while (reader.read(characters) >= 0) {
                    characters.fill('\u0000')
                }
            }
        } finally {
            characters.fill('\u0000')
        }
    }

    private fun discardExpiredStagingFiles() {
        val cutoff = System.currentTimeMillis() - STAGING_RETENTION_MS
        canonicalStagingDirectory.listFiles()?.forEach { candidate ->
            val lastModified = candidate.lastModified()
            if (
                candidate.isFile &&
                (candidate.name.endsWith(".part") || candidate.name.endsWith(".ready")) &&
                lastModified > 0 &&
                lastModified < cutoff
            ) {
                runCatching(candidate::delete)
            }
        }
    }

    private companion object {
        const val UPLOAD_CHUNK_BYTES = 48 * 1_024
        const val STAGING_RETENTION_MS = 60L * 60L * 1_000L
        const val ZERO_NONCE = "00000000000000000000000000000000"
        val STAGING_NONCE = Regex("[0-9a-f]{32}")
    }
}

/** Keeps an optional OP211 display name safe to show without interpreting its extension. */
internal object AndroidProfileFileSourceMetadataPolicy {
    private const val FALLBACK_NAME = "profile.yaml"
    private val UNSAFE_NAME_CHARACTERS = setOf('/', '\\', ':', '*', '?', '"', '<', '>', '|')

    fun safeDisplayName(value: String?): String {
        val baseName = value
            ?.trim()
            ?.substringAfterLast('/')
            ?.substringAfterLast('\\')
            .orEmpty()
        val cleaned = buildString(baseName.length) {
            baseName.forEach { character ->
                append(
                    if (character.isISOControl() || character in UNSAFE_NAME_CHARACTERS) {
                        '_'
                    } else {
                        character
                    },
                )
            }
        }.trim().trim('.')
        if (cleaned.isEmpty()) return FALLBACK_NAME
        val encoded = cleaned.toByteArray(Charsets.UTF_8)
        return try {
            if (encoded.size <= AndroidStagedProfileFileActivityResult.MAX_SOURCE_NAME_BYTES) {
                cleaned
            } else {
                FALLBACK_NAME
            }
        } finally {
            encoded.fill(0)
        }
    }
}

/** Minimal main-thread scheduler kept free of Android types for deterministic JVM tests. */
internal interface AndroidActivityRequestMainThreadPort {
    fun isMainThread(): Boolean

    fun post(action: Runnable): Boolean
}

/**
 * Runs framework-sensitive Activity work on the main thread. Background callers wait only for the
 * configured queue bound. A rejected or still-queued timed-out task is fenced so it cannot launch
 * later; once the main thread claims the synchronous framework call, the caller observes its exact
 * outcome instead of publishing failure before a system UI side effect can complete.
 */
internal class AndroidActivityRequestMainThreadHandoff(
    private val port: AndroidActivityRequestMainThreadPort,
    private val waitTimeoutMs: Long = DEFAULT_WAIT_TIMEOUT_MS,
) {
    init {
        require(waitTimeoutMs in 1..MAX_WAIT_TIMEOUT_MS) {
            "Activity request main-thread wait is outside the bounded range"
        }
    }

    fun <T> run(action: () -> T): T {
        if (port.isMainThread()) return action()

        val state = AtomicReference(MainThreadTaskState.Queued)
        val completed = CountDownLatch(1)
        val outcome = AtomicReference<Result<T>?>(null)
        val accepted = port.post(
            Runnable {
                if (!state.compareAndSet(MainThreadTaskState.Queued, MainThreadTaskState.Running)) {
                    return@Runnable
                }
                outcome.set(runCatching(action))
                state.set(MainThreadTaskState.Completed)
                completed.countDown()
            },
        )
        if (!accepted) {
            if (state.compareAndSet(MainThreadTaskState.Queued, MainThreadTaskState.Cancelled)) {
                throw AndroidActivityRequestMainThreadException(
                    "Android main looper rejected Activity request work",
                )
            }
            awaitClaimedCompletion(completed)
            return requireNotNull(outcome.get()).getOrThrow()
        }

        val finished = try {
            completed.await(waitTimeoutMs, TimeUnit.MILLISECONDS)
        } catch (interrupted: InterruptedException) {
            if (state.compareAndSet(MainThreadTaskState.Queued, MainThreadTaskState.Cancelled)) {
                Thread.currentThread().interrupt()
                throw AndroidActivityRequestMainThreadException(
                    "Activity request main-thread wait was interrupted",
                    interrupted,
                )
            }
            awaitClaimedCompletion(completed, restoreInterrupt = true)
            return requireNotNull(outcome.get()).getOrThrow()
        }
        if (!finished) {
            if (state.compareAndSet(MainThreadTaskState.Queued, MainThreadTaskState.Cancelled)) {
                throw AndroidActivityRequestMainThreadException(
                    "Activity request main-thread work timed out before execution",
                )
            }
            awaitClaimedCompletion(completed)
        }
        return requireNotNull(outcome.get()) {
            "completed Activity request main-thread work has no outcome"
        }.getOrThrow()
    }

    private fun awaitClaimedCompletion(
        completed: CountDownLatch,
        restoreInterrupt: Boolean = false,
    ) {
        var interrupted = restoreInterrupt
        while (true) {
            try {
                completed.await()
                break
            } catch (_: InterruptedException) {
                interrupted = true
            }
        }
        if (interrupted) Thread.currentThread().interrupt()
    }

    private enum class MainThreadTaskState {
        Queued,
        Running,
        Completed,
        Cancelled,
    }

    private companion object {
        const val DEFAULT_WAIT_TIMEOUT_MS = 2_000L
        const val MAX_WAIT_TIMEOUT_MS = 5_000L
    }
}

internal class AndroidActivityRequestMainThreadException(
    message: String,
    cause: Throwable? = null,
) : IllegalStateException(message, cause)

/** Handler-like port kept generic so its adapter remains JVM-testable. */
internal interface AndroidActivityRequestFrameworkSchedulePort<TaskRef> {
    fun postDelayed(delayMs: Long, action: () -> Unit): TaskRef

    fun cancel(task: TaskRef)
}

internal class AndroidActivityRequestFrameworkScheduler<TaskRef>(
    private val port: AndroidActivityRequestFrameworkSchedulePort<TaskRef>,
) : AndroidActivityRequestScheduler {
    override fun schedule(
        delayMs: Long,
        action: () -> Unit,
    ): AndroidActivityRequestScheduledTask {
        require(delayMs > 0) { "Activity request framework delay must be positive" }
        val state = AtomicReference(ScheduledTaskState.Scheduled)
        val task = port.postDelayed(delayMs) {
            if (!state.compareAndSet(ScheduledTaskState.Scheduled, ScheduledTaskState.Running)) {
                return@postDelayed
            }
            try {
                action()
            } finally {
                state.set(ScheduledTaskState.Completed)
            }
        }
        return AndroidActivityRequestScheduledTask {
            if (state.compareAndSet(ScheduledTaskState.Scheduled, ScheduledTaskState.Cancelled)) {
                port.cancel(task)
            }
        }
    }

    private enum class ScheduledTaskState {
        Scheduled,
        Running,
        Completed,
        Cancelled,
    }
}

/**
 * Process-lifetime owner of one broker. Activity generations are allocated here, never by an
 * Activity instance, so a late destroy/callback cannot alias its replacement.
 */
internal class AndroidProcessActivityRequestBrokerOwner<TaskRef>(
    clock: AndroidActivityRequestClock,
    schedulePort: AndroidActivityRequestFrameworkSchedulePort<TaskRef>,
    capacity: Int = 64,
    maxRequestTtlMs: Long = AndroidActivityRequestLimits.PROFILE_FILE_TTL_MS,
) : AutoCloseable {
    private val lock = Any()
    private var nextActivityGeneration = 0L
    private var closed = false

    val broker = AndroidActivityRequestBroker(
        clock = clock,
        scheduler = AndroidActivityRequestFrameworkScheduler(schedulePort),
        capacity = capacity,
        maxRequestTtlMs = maxRequestTtlMs,
    )

    fun attachActivity(
        framework: AndroidActivityRequestFrameworkPort,
    ): AndroidActivityRequestLifecycleAdapter {
        val generation = synchronized(lock) {
            check(!closed) { "Activity request process owner is closed" }
            check(nextActivityGeneration < Long.MAX_VALUE) {
                "Activity request Activity generation is exhausted"
            }
            nextActivityGeneration += 1
            nextActivityGeneration
        }
        val session = AndroidActivityRequestActivitySession(
            activityGeneration = generation,
            initialResumeSequence = CREATION_RESUME_SEQUENCE,
        )
        val launcher = AndroidActivityRequestFrameworkLauncher(framework, session)
        val attached = broker.attachActivity(
            activityGeneration = generation,
            resumeSequence = session.resumeSequence(),
            launcher = launcher,
        ) as? AndroidActivityRequestAttachResult.Attached
            ?: error("Activity request broker rejected a process-owned Activity generation")
        session.adoptTransferredOwners(attached)
        return AndroidActivityRequestLifecycleAdapter(
            broker = broker,
            framework = framework,
            session = session,
        )
    }

    override fun close() {
        synchronized(lock) {
            if (closed) return
            closed = true
        }
        broker.close()
    }

    private companion object {
        const val CREATION_RESUME_SEQUENCE = 1L
    }
}

/** Activity lifecycle and callback boundary; it contains no Android framework types. */
internal class AndroidActivityRequestLifecycleAdapter(
    private val broker: AndroidActivityRequestBroker,
    private val framework: AndroidActivityRequestFrameworkPort,
    private val session: AndroidActivityRequestActivitySession,
) {
    val activityGeneration: Long
        get() = session.activityGeneration

    fun onResume(): AndroidActivityRequestCallbackResult {
        val resume = session.beginResume()
        val result = broker.onResume(
            fence = resume.fence,
            completeSettingsReturn = resume.completeSettingsReturn,
        )
        session.finishResume(resume, result)
        return result
    }

    fun onPause() {
        session.onPause()
    }

    fun onRequestPermissionsResult(
        requestCode: Int,
        granted: Boolean?,
    ): AndroidActivityRequestCallbackResult {
        val callbackFence = session.callbackOwner(requestCode)
            ?: return AndroidActivityRequestCallbackResult.Rejected(
                AndroidActivityRequestCallbackRejection.NoMatchingRequest,
            )
        val permanentlyDenied = granted == false &&
            !framework.shouldShowNotificationPermissionRationale()
        val result = broker.onRequestPermissionsResult(
            callbackFence = callbackFence,
            granted = granted,
            permanentlyDenied = permanentlyDenied,
        )
        when (result) {
            is AndroidActivityRequestCallbackResult.Applied -> {
                session.clearCallbackOwner(requestCode, callbackFence)
                // Only a matching, answered prompt counts. Cancellation and lost
                // callbacks must not prevent a later first request.
                if (granted != null) framework.markNotificationPromptAnswered()
            }
            is AndroidActivityRequestCallbackResult.Rejected -> if (
                result.reason in setOf(
                    // The framework has returned this exact callback, even if the broker's
                    // bounded expired receipt was already reclaimed. Its request code is free.
                    AndroidActivityRequestCallbackRejection.NoMatchingRequest,
                    AndroidActivityRequestCallbackRejection.RequestAlreadyTerminal,
                    AndroidActivityRequestCallbackRejection.RequestExpired,
                )
            ) {
                session.clearCallbackOwner(requestCode, callbackFence)
            }
        }
        return result
    }

    fun onDiagnosticsExportActivityResult(
        requestCode: Int,
        successful: Boolean,
        destinationURI: String?,
    ): AndroidDiagnosticsExportWriteClaimResult {
        val callbackFence = session.callbackOwner(requestCode)
            ?: return AndroidDiagnosticsExportWriteClaimResult.Rejected(
                AndroidActivityRequestCallbackRejection.NoMatchingRequest,
            )
        val result = when {
            !successful -> broker.onActivityResult(
                callbackFence,
                AndroidActivityRequestActivityResult.Cancelled(),
            ).toDiagnosticsExportClaimResult()
            destinationURI.isNullOrBlank() -> broker.onActivityResult(
                callbackFence,
                AndroidActivityRequestActivityResult.Failed(DIAGNOSTICS_DESTINATION_FAILURE),
            ).toDiagnosticsExportClaimResult()
            else -> broker.claimDiagnosticsExportWrite(callbackFence, destinationURI)
        }
        when (result) {
            is AndroidDiagnosticsExportWriteClaimResult.Claimed,
            is AndroidDiagnosticsExportWriteClaimResult.Terminalized,
            -> session.clearCallbackOwner(requestCode, callbackFence)
            is AndroidDiagnosticsExportWriteClaimResult.Rejected -> if (
                result.reason in setOf(
                    AndroidActivityRequestCallbackRejection.NoMatchingRequest,
                    AndroidActivityRequestCallbackRejection.CallbackAlreadyClaimed,
                    AndroidActivityRequestCallbackRejection.RequestAlreadyTerminal,
                    AndroidActivityRequestCallbackRejection.RequestExpired,
                )
            ) {
                session.clearCallbackOwner(requestCode, callbackFence)
            }
        }
        return result
    }

    fun onProfileFileActivityResult(
        requestCode: Int,
        successful: Boolean,
        sourceURI: String?,
    ): AndroidProfileFileReadClaimResult {
        val callbackFence = session.callbackOwner(requestCode)
            ?: return AndroidProfileFileReadClaimResult.Rejected(
                AndroidActivityRequestCallbackRejection.NoMatchingRequest,
            )
        val result = when {
            !successful -> broker.onActivityResult(
                callbackFence,
                AndroidActivityRequestActivityResult.Cancelled(),
            ).toProfileFileClaimResult()
            sourceURI.isNullOrBlank() -> broker.onActivityResult(
                callbackFence,
                AndroidActivityRequestActivityResult.Failed(PROFILE_SOURCE_FAILURE),
            ).toProfileFileClaimResult()
            else -> broker.claimProfileFileRead(callbackFence, sourceURI)
        }
        when (result) {
            is AndroidProfileFileReadClaimResult.Claimed,
            is AndroidProfileFileReadClaimResult.Terminalized,
            -> session.clearCallbackOwner(requestCode, callbackFence)
            is AndroidProfileFileReadClaimResult.Rejected -> if (
                result.reason in setOf(
                    AndroidActivityRequestCallbackRejection.NoMatchingRequest,
                    AndroidActivityRequestCallbackRejection.CallbackAlreadyClaimed,
                    AndroidActivityRequestCallbackRejection.RequestAlreadyTerminal,
                    AndroidActivityRequestCallbackRejection.RequestExpired,
                )
            ) {
                session.clearCallbackOwner(requestCode, callbackFence)
            }
        }
        return result
    }

    private fun AndroidActivityRequestCallbackResult.toDiagnosticsExportClaimResult():
        AndroidDiagnosticsExportWriteClaimResult = when (this) {
        is AndroidActivityRequestCallbackResult.Applied ->
            AndroidDiagnosticsExportWriteClaimResult.Terminalized(receipt)
        is AndroidActivityRequestCallbackResult.Rejected ->
            AndroidDiagnosticsExportWriteClaimResult.Rejected(reason)
    }

    private fun AndroidActivityRequestCallbackResult.toProfileFileClaimResult():
        AndroidProfileFileReadClaimResult = when (this) {
        is AndroidActivityRequestCallbackResult.Applied ->
            AndroidProfileFileReadClaimResult.Terminalized(receipt)
        is AndroidActivityRequestCallbackResult.Rejected ->
            AndroidProfileFileReadClaimResult.Rejected(reason)
    }

    fun detach(): Boolean {
        session.detach()
        return broker.detachActivity(activityGeneration)
    }

    private companion object {
        val DIAGNOSTICS_DESTINATION_FAILURE = AndroidActivityRequestFailure(
            code = "DIAGNOSTICS_EXPORT_DESTINATION_INVALID",
            message = "diagnostics export destination URI is unavailable",
            retryable = false,
        )
        val PROFILE_SOURCE_FAILURE = AndroidActivityRequestFailure(
            code = "PROFILE_FILE_SOURCE_INVALID",
            message = "profile file source URI is unavailable",
            retryable = false,
        )
    }
}

/** OP207/OP208/OP210/OP211 launcher backed only by the narrow framework port above. */
internal class AndroidActivityRequestFrameworkLauncher(
    private val framework: AndroidActivityRequestFrameworkPort,
    private val session: AndroidActivityRequestActivitySession,
) : AndroidActivityRequestLauncher {
    override fun launch(request: AndroidActivityRequestLaunch): AndroidActivityRequestLaunchOutcome =
        when (val payload = request.intent.payload) {
            AndroidActivityRequestPayload.EnsureNotificationPermission ->
                launchNotificationPermission(request.callbackFence)
            is AndroidActivityRequestPayload.OpenPlatformSettings ->
                launchSettings(payload.destination)
            is AndroidActivityRequestPayload.ExportDiagnostics ->
                launchDiagnosticsExport(request.callbackFence, payload.manifest)
            AndroidActivityRequestPayload.PickProfileFile ->
                launchProfileFilePicker(request.callbackFence)
        }

    private fun launchNotificationPermission(
        callbackFence: AndroidActivityCallbackFence,
    ): AndroidActivityRequestLaunchOutcome {
        if (!framework.notificationPermissionRequired) {
            return completedPermission(
                granted = true,
                required = false,
                requested = false,
            )
        }
        if (framework.hasNotificationPermission()) {
            return completedPermission(
                granted = true,
                required = true,
                requested = false,
            )
        }
        if (!session.isResumed()) {
            return AndroidActivityRequestLaunchOutcome.Failed(NOT_RESUMED_FAILURE)
        }
        // An older installation may already have a denial known to Android.
        // Never infer a grant or permanent denial from prompt history.
        if (framework.notificationPromptAnswered() || framework.shouldShowNotificationPermissionRationale()) {
            return completedPermission(granted = false, required = true, requested = false)
        }
        session.bindCallbackOwner(NOTIFICATION_PERMISSION_REQUEST_CODE, callbackFence)
        return try {
            if (framework.requestNotificationPermission(NOTIFICATION_PERMISSION_REQUEST_CODE)) {
                AndroidActivityRequestLaunchOutcome.Launched
            } else {
                session.clearCallbackOwner(NOTIFICATION_PERMISSION_REQUEST_CODE, callbackFence)
                AndroidActivityRequestLaunchOutcome.Failed(PERMISSION_UNAVAILABLE_FAILURE)
            }
        } catch (failure: Exception) {
            session.clearCallbackOwner(NOTIFICATION_PERMISSION_REQUEST_CODE, callbackFence)
            throw failure
        }
    }

    private fun launchSettings(
        requested: AndroidActivityBrokerSettingsDestination,
    ): AndroidActivityRequestLaunchOutcome {
        if (!session.isResumed()) {
            return AndroidActivityRequestLaunchOutcome.Failed(NOT_RESUMED_FAILURE)
        }
        settingsFallbacks(requested).forEach { destination ->
            val launched = try {
                framework.launchSettings(destination)
            } catch (_: SecurityException) {
                false
            }
            if (launched) {
                session.markSettingsLaunched()
                return AndroidActivityRequestLaunchOutcome.SettingsLaunched(destination)
            }
        }
        return AndroidActivityRequestLaunchOutcome.Failed(SETTINGS_UNAVAILABLE_FAILURE)
    }

    private fun launchDiagnosticsExport(
        callbackFence: AndroidActivityCallbackFence,
        manifest: AndroidActivityDiagnosticsExportManifest,
    ): AndroidActivityRequestLaunchOutcome {
        if (!session.isResumed()) {
            return AndroidActivityRequestLaunchOutcome.Failed(NOT_RESUMED_FAILURE)
        }
        session.bindCallbackOwner(DIAGNOSTICS_EXPORT_REQUEST_CODE, callbackFence)
        return try {
            if (
                framework.launchDiagnosticsExport(
                    fileName = manifest.fileName,
                    mediaType = manifest.mediaType,
                    requestCode = DIAGNOSTICS_EXPORT_REQUEST_CODE,
                )
            ) {
                AndroidActivityRequestLaunchOutcome.Launched
            } else {
                session.clearCallbackOwner(DIAGNOSTICS_EXPORT_REQUEST_CODE, callbackFence)
                AndroidActivityRequestLaunchOutcome.Failed(DIAGNOSTICS_EXPORT_UNAVAILABLE_FAILURE)
            }
        } catch (failure: Exception) {
            session.clearCallbackOwner(DIAGNOSTICS_EXPORT_REQUEST_CODE, callbackFence)
            throw failure
        }
    }

    private fun launchProfileFilePicker(
        callbackFence: AndroidActivityCallbackFence,
    ): AndroidActivityRequestLaunchOutcome {
        if (!session.isResumed()) {
            return AndroidActivityRequestLaunchOutcome.Failed(NOT_RESUMED_FAILURE)
        }
        session.bindCallbackOwner(PROFILE_FILE_REQUEST_CODE, callbackFence)
        return try {
            if (framework.launchProfileFilePicker(PROFILE_FILE_REQUEST_CODE)) {
                AndroidActivityRequestLaunchOutcome.Launched
            } else {
                session.clearCallbackOwner(PROFILE_FILE_REQUEST_CODE, callbackFence)
                AndroidActivityRequestLaunchOutcome.Failed(PROFILE_FILE_UNAVAILABLE_FAILURE)
            }
        } catch (failure: Exception) {
            session.clearCallbackOwner(PROFILE_FILE_REQUEST_CODE, callbackFence)
            throw failure
        }
    }

    private fun completedPermission(
        granted: Boolean,
        required: Boolean,
        requested: Boolean,
    ): AndroidActivityRequestLaunchOutcome.Completed =
        AndroidActivityRequestLaunchOutcome.Completed(
            AndroidActivityRequestTerminalOutcome.NotificationPermission(
                AndroidNotificationPermissionActivityResult(
                    granted = granted,
                    required = required,
                    requested = requested,
                ),
            ),
        )

    private fun settingsFallbacks(
        requested: AndroidActivityBrokerSettingsDestination,
    ): List<AndroidActivityBrokerSettingsDestination> = when (requested) {
        AndroidActivityBrokerSettingsDestination.ApplicationDetails -> listOf(
            AndroidActivityBrokerSettingsDestination.ApplicationDetails,
            AndroidActivityBrokerSettingsDestination.General,
        )
        AndroidActivityBrokerSettingsDestination.General -> listOf(
            AndroidActivityBrokerSettingsDestination.General,
        )
        AndroidActivityBrokerSettingsDestination.BatteryOptimization -> listOf(
            AndroidActivityBrokerSettingsDestination.BatteryOptimization,
            AndroidActivityBrokerSettingsDestination.ApplicationDetails,
            AndroidActivityBrokerSettingsDestination.General,
        )
    }

    companion object {
        const val NOTIFICATION_PERMISSION_REQUEST_CODE = 4203
        const val DIAGNOSTICS_EXPORT_REQUEST_CODE = 4204
        const val PROFILE_FILE_REQUEST_CODE = 4205

        private val NOT_RESUMED_FAILURE = AndroidActivityRequestFailure(
            code = "ACTIVITY_NOT_RESUMED",
            message = "Activity request requires a resumed Activity",
            retryable = true,
        )
        private val PERMISSION_UNAVAILABLE_FAILURE = AndroidActivityRequestFailure(
            code = "ACTIVITY_PERMISSION_UNAVAILABLE",
            message = "notification permission request is unavailable",
            retryable = true,
        )
        private val SETTINGS_UNAVAILABLE_FAILURE = AndroidActivityRequestFailure(
            code = "ACTIVITY_SETTINGS_UNAVAILABLE",
            message = "requested settings destination is unavailable",
            retryable = true,
        )
        private val DIAGNOSTICS_EXPORT_UNAVAILABLE_FAILURE = AndroidActivityRequestFailure(
            code = "DIAGNOSTICS_EXPORT_UNAVAILABLE",
            message = "diagnostics export document creator is unavailable",
            retryable = true,
        )
        private val PROFILE_FILE_UNAVAILABLE_FAILURE = AndroidActivityRequestFailure(
            code = "PROFILE_FILE_PICKER_UNAVAILABLE",
            message = "profile file document picker is unavailable",
            retryable = true,
        )
    }
}

/** Exact requestCode-to-fence registry plus lifecycle gates for one Activity generation. */
internal class AndroidActivityRequestActivitySession(
    val activityGeneration: Long,
    initialResumeSequence: Long,
) {
    private val lock = Any()
    private val callbackOwners = mutableMapOf<Int, AndroidActivityCallbackFence>()
    private var resumeSequence = initialResumeSequence
    private var resumed = false
    private var detached = false
    private var settingsAwaitingReturn = false
    private var settingsDepartureObserved = false

    init {
        require(activityGeneration > 0) { "Activity session generation must be positive" }
        require(initialResumeSequence > 0) { "Activity creation fence must be positive" }
    }

    fun resumeSequence(): Long = synchronized(lock) { resumeSequence }

    fun isResumed(): Boolean = synchronized(lock) { resumed && !detached }

    fun bindCallbackOwner(requestCode: Int, fence: AndroidActivityCallbackFence) {
        require(requestCode > 0) { "Activity callback request code must be positive" }
        require(fence.activityGeneration == activityGeneration) {
            "Activity callback fence generation differs from its session"
        }
        synchronized(lock) {
            check(!detached) { "detached Activity session cannot own a callback" }
            val existing = callbackOwners[requestCode]
            check(existing == null || existing == fence) {
                "Activity request code is already bound to another callback fence"
            }
            callbackOwners[requestCode] = fence
        }
    }

    fun callbackOwner(requestCode: Int): AndroidActivityCallbackFence? = synchronized(lock) {
        callbackOwners[requestCode]
    }

    fun clearCallbackOwner(requestCode: Int, fence: AndroidActivityCallbackFence) {
        synchronized(lock) {
            if (callbackOwners[requestCode] == fence) callbackOwners.remove(requestCode)
        }
    }

    fun markSettingsLaunched() {
        synchronized(lock) {
            check(resumed && !detached) { "settings cannot launch from a non-resumed Activity" }
            settingsAwaitingReturn = true
            settingsDepartureObserved = false
        }
    }

    fun onPause() {
        synchronized(lock) {
            resumed = false
            if (settingsAwaitingReturn) settingsDepartureObserved = true
        }
    }

    fun beginResume(): ResumeTransition = synchronized(lock) {
        check(!detached) { "detached Activity session cannot resume" }
        check(resumeSequence < Long.MAX_VALUE) { "Activity resume sequence is exhausted" }
        resumeSequence += 1
        ResumeTransition(
            fence = AndroidActivityResumeFence(activityGeneration, resumeSequence),
            completeSettingsReturn = settingsAwaitingReturn && settingsDepartureObserved,
        )
    }

    fun finishResume(
        transition: ResumeTransition,
        result: AndroidActivityRequestCallbackResult,
    ) {
        synchronized(lock) {
            check(transition.fence.activityGeneration == activityGeneration) {
                "Activity resume transition belongs to another generation"
            }
            resumed = true
            if (
                transition.completeSettingsReturn &&
                (
                    result is AndroidActivityRequestCallbackResult.Applied ||
                        result is AndroidActivityRequestCallbackResult.Rejected &&
                        result.reason in setOf(
                            AndroidActivityRequestCallbackRejection.NoMatchingRequest,
                            AndroidActivityRequestCallbackRejection.RequestAlreadyTerminal,
                            AndroidActivityRequestCallbackRejection.RequestExpired,
                        )
                    )
            ) {
                settingsAwaitingReturn = false
                settingsDepartureObserved = false
            }
        }
    }

    fun adoptTransferredOwners(attached: AndroidActivityRequestAttachResult.Attached) {
        require(attached.activityGeneration == activityGeneration) {
            "attached Activity generation differs from its session"
        }
        synchronized(lock) {
            attached.callbackOwners
                .filter { fence ->
                    fence.activityGeneration == activityGeneration &&
                        fence.ref.operation in setOf(
                            AndroidActivityRequestOperation.EnsureNotificationPermission,
                            AndroidActivityRequestOperation.ExportDiagnostics,
                            AndroidActivityRequestOperation.PickProfileFile,
                        )
                }
                .forEach { fence ->
                    val requestCode = when (fence.ref.operation) {
                        AndroidActivityRequestOperation.EnsureNotificationPermission ->
                            AndroidActivityRequestFrameworkLauncher.NOTIFICATION_PERMISSION_REQUEST_CODE
                        AndroidActivityRequestOperation.ExportDiagnostics ->
                            AndroidActivityRequestFrameworkLauncher.DIAGNOSTICS_EXPORT_REQUEST_CODE
                        AndroidActivityRequestOperation.PickProfileFile ->
                            AndroidActivityRequestFrameworkLauncher.PROFILE_FILE_REQUEST_CODE
                        else -> error("unsupported transferred Activity callback owner")
                    }
                    callbackOwners[requestCode] = fence
                }
            if (
                attached.receipts.any { receipt ->
                    receipt.ref.operation == AndroidActivityRequestOperation.OpenPlatformSettings &&
                        receipt.state == AndroidActivityRequestState.Pending &&
                        receipt.settingsActivity?.launched == true
                }
            ) {
                settingsAwaitingReturn = true
                // Reattachment itself proves that the prior Activity instance left the foreground.
                settingsDepartureObserved = true
            }
        }
    }

    fun detach() {
        synchronized(lock) {
            resumed = false
            detached = true
        }
    }

    data class ResumeTransition(
        val fence: AndroidActivityResumeFence,
        val completeSettingsReturn: Boolean,
    )
}
