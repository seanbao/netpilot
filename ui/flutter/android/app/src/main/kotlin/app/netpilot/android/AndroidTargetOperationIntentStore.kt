package app.netpilot.android

import android.system.Os
import android.system.OsConstants
import app.netpilot.contract.v1.*
import java.io.File
import java.io.FileOutputStream
import java.io.RandomAccessFile
import java.nio.ByteBuffer
import java.security.MessageDigest
import java.util.UUID
import java.util.concurrent.ConcurrentHashMap

internal class TargetIntentConflict : IllegalStateException("pending target operation changed; reload")
internal class TargetIntentStorageFailure : IllegalStateException("pending target operation storage is unavailable; outcome must be reloaded")

/** One private UI intent slot. Never executes or queries the retained command. */
internal class AndroidTargetOperationIntentStore(
    file: File,
    private val nowMs: () -> Long = System::currentTimeMillis,
    private val nextRevision: () -> String = { "pti1_" + UUID.randomUUID().toString().replace("-", "") },
    private val syncDirectory: (File) -> Unit = ::syncTargetIntentDirectory,
    private val phase: (String) -> Unit = {}, // Deterministic storage fault injection.
) : AndroidControlV1TargetOperationIntentOperations {
    private val file = file.canonicalFile
    private val monitor = monitors.computeIfAbsent(this.file.path) { Any() }

    override fun execute(request: TargetOperationIntentRequest): TargetOperationIntentResponse {
        AndroidControlV1UsageTracker.targetIntentAction(request.actionCase.name)
        AndroidTargetOperationIntentValidation.request(request)
        try {
            return locked {
                val before = load()
                val after = when (request.actionCase) {
                    TargetOperationIntentRequest.ActionCase.READ -> before
                    TargetOperationIntentRequest.ActionCase.CREATE -> create(before, request.create)
                    TargetOperationIntentRequest.ActionCase.DELETE -> delete(before, request.delete)
                    else -> throw IllegalArgumentException("missing target intent action")
                }
                TargetOperationIntentResponse.newBuilder().setSnapshot(after.snapshot).build()
            }
        } catch (error: TargetIntentConflict) {
            throw error
        } catch (error: IllegalArgumentException) {
            throw error
        } catch (_: Exception) {
            // Rename may have succeeded before directory fsync failed. Never
            // claim the previous value survived or turn a read error into empty.
            throw TargetIntentStorageFailure()
        }
    }

    private fun <T> locked(block: () -> T): T = synchronized(monitor) {
        val parent = requireNotNull(file.parentFile)
        if (!parent.exists()) {
            check(parent.mkdirs())
            privateFile(parent, directory = true)
            syncDirectory(requireNotNull(parent.parentFile))
        }
        check(parent.isDirectory)
        val lockFile = File(parent, "${file.name}.lock")
        RandomAccessFile(lockFile, "rw").use { lock ->
            privateFile(lockFile)
            lock.channel.lock().use { block() }
        }
    }

    private fun load(): TargetOperationIntentDiskRecord {
        if (!file.exists()) return TargetOperationIntentDiskRecord.newBuilder().setSchemaVersion(1)
            .setSnapshot(TargetOperationIntentSnapshot.newBuilder().setRevision(EMPTY_REVISION)).build()
        check(file.isFile && file.length() in HEADER_BYTES.toLong()..MAX_DISK_BYTES.toLong())
        val bytes = file.inputStream().use { input ->
            val out = java.io.ByteArrayOutputStream()
            val buffer = ByteArray(4096)
            while (true) {
                val count = input.read(buffer)
                if (count < 0) break
                check(out.size() + count <= MAX_DISK_BYTES)
                out.write(buffer, 0, count)
            }
            out.toByteArray()
        }
        try {
            val header = ByteBuffer.wrap(bytes)
            check(header.int == MAGIC && header.int == bytes.size - HEADER_BYTES)
            val expected = ByteArray(32).also(header::get)
            val payload = bytes.copyOfRange(HEADER_BYTES, bytes.size)
            try {
                check(MessageDigest.isEqual(expected, MessageDigest.getInstance("SHA-256").digest(payload)))
                val record = TargetOperationIntentDiskRecord.parseFrom(payload)
                validateRecord(record)
                // A preceding write might have failed after rename. A read
                // returning its revision must establish durability before the
                // caller can rely on that version in a subsequent create CAS.
                RandomAccessFile(file, "rw").use { it.fd.sync() }
                syncDirectory(requireNotNull(file.parentFile))
                return record
            } finally { payload.fill(0) }
        } finally { bytes.fill(0) }
    }

    private fun create(before: TargetOperationIntentDiskRecord, request: CreateTargetOperationIntent): TargetOperationIntentDiskRecord {
        val current = before.snapshot
        if (current.hasIntent()) {
            // Only a retry of the identical create against its original empty
            // revision is idempotent. It is never a write over the current slot.
            if (before.previousRevision == request.expectedRevision && current.intent == request.intent) return before
            throw TargetIntentConflict()
        }
        if (current.revision != request.expectedRevision) throw TargetIntentConflict()
        val input = request.intent
        require(input.createdUnixMs <= nowMs() + 5 * 60 * 1000L)
        val after = TargetOperationIntentDiskRecord.newBuilder().setSchemaVersion(1)
            .setPreviousRevision(current.revision)
            .setSnapshot(TargetOperationIntentSnapshot.newBuilder().setRevision(revision(current.revision)).setIntent(input)).build()
        save(after)
        return after
    }

    private fun delete(before: TargetOperationIntentDiskRecord, request: DeleteTargetOperationIntent): TargetOperationIntentDiskRecord {
        val current = before.snapshot
        if (!current.hasIntent()) {
            if (before.previousRevision == request.expectedRevision && before.deletedIntentId == request.expectedIntentId &&
                before.deletedIntentSha256 == request.expectedIntentSha256) return before
            throw TargetIntentConflict()
        }
        if (current.revision != request.expectedRevision || current.intent.intentId != request.expectedIntentId ||
            intentSHA256(current.intent) != request.expectedIntentSha256) throw TargetIntentConflict()
        val after = TargetOperationIntentDiskRecord.newBuilder().setSchemaVersion(1)
            .setPreviousRevision(current.revision).setDeletedIntentId(request.expectedIntentId).setDeletedIntentSha256(request.expectedIntentSha256)
            .setSnapshot(TargetOperationIntentSnapshot.newBuilder().setRevision(revision(current.revision))).build()
        save(after)
        return after
    }

    private fun revision(previous: String): String = nextRevision().also {
        check(AndroidTargetOperationIntentValidation.revision(it) && it != EMPTY_REVISION && it != previous)
    }

    private fun save(record: TargetOperationIntentDiskRecord) {
        validateRecord(record)
        val payload = record.toByteArray()
        val bytes = ByteBuffer.allocate(HEADER_BYTES + payload.size).putInt(MAGIC).putInt(payload.size)
            .put(MessageDigest.getInstance("SHA-256").digest(payload)).put(payload).array()
        check(bytes.size <= MAX_DISK_BYTES)
        val parent = requireNotNull(file.parentFile)
        // The OS lock permits one fixed staging slot. A process crash cannot
        // accumulate unbounded orphan files, and this slot is never replayed.
        val temporary = File(parent, ".${file.name}.pending")
        try {
            if (!temporary.exists()) check(temporary.createNewFile())
            check(temporary.isFile)
            privateFile(temporary)
            phase("before_write")
            FileOutputStream(temporary).use { output ->
                output.write(bytes)
                phase("before_file_sync")
                output.fd.sync()
            }
            phase("before_rename")
            check(temporary.renameTo(file))
            phase("after_rename")
            syncDirectory(parent)
            phase("after_directory_sync")
        } finally {
            temporary.delete()
            bytes.fill(0)
            payload.fill(0)
        }
    }

    private fun validateRecord(record: TargetOperationIntentDiskRecord) {
        check(record.schemaVersion == 1 && record.hasSnapshot() && record.snapshot.revision != EMPTY_REVISION)
        AndroidTargetOperationIntentValidation.snapshot(record.snapshot)
        check(AndroidTargetOperationIntentValidation.revision(record.previousRevision) && record.previousRevision != record.snapshot.revision)
        if (record.snapshot.hasIntent()) {
            check(record.deletedIntentId.isEmpty() && record.deletedIntentSha256.isEmpty())
        } else {
            check(AndroidTargetOperationIntentValidation.intentID(record.deletedIntentId) &&
                AndroidTargetOperationIntentValidation.hash(record.deletedIntentSha256) && record.previousRevision != EMPTY_REVISION)
        }
    }

    companion object {
        const val EMPTY_REVISION = "pti1_empty"
        const val MAX_DISK_BYTES = 40 * 1024
        private const val HEADER_BYTES = 40
        private const val MAGIC = 0x4e505431 // NPT1
        private val monitors = ConcurrentHashMap<String, Any>()
        fun intentSHA256(intent: TargetOperationIntent): String = "sha256:" + MessageDigest.getInstance("SHA-256")
            .digest(intent.toByteArray()).joinToString("") { "%02x".format(it) }
    }
}

internal fun interface AndroidControlV1TargetOperationIntentOperations {
    fun execute(request: TargetOperationIntentRequest): TargetOperationIntentResponse
}

private fun privateFile(file: File, directory: Boolean = false) {
    check(file.setReadable(false, false) && file.setWritable(false, false))
    check(file.setReadable(true, true) && file.setWritable(true, true))
    if (directory) check(file.setExecutable(false, false) && file.setExecutable(true, true))
}

private fun syncTargetIntentDirectory(directory: File) {
    val descriptor = Os.open(directory.absolutePath, OsConstants.O_RDONLY, 0)
    try {
        check(OsConstants.S_ISDIR(Os.fstat(descriptor).st_mode))
        Os.fsync(descriptor)
    } finally { Os.close(descriptor) }
}

/** Syntax and exact-command binding only; no owner/permission refresh here. */
internal object AndroidTargetOperationIntentValidation {
    private val revisionPattern = Regex("pti1_[0-9a-f]{32}")
    private val intentPattern = Regex("toi1_[0-9a-f]{32}")
    private val hashPattern = Regex("sha256:[0-9a-f]{64}")
    private val mutationPattern = Regex("m1:([1-9][0-9]*):([1-9][0-9]*):([0-9a-f]{32})")
    fun revision(value: String) = value == AndroidTargetOperationIntentStore.EMPTY_REVISION || revisionPattern.matches(value)
    fun intentID(value: String) = intentPattern.matches(value)
    fun hash(value: String) = hashPattern.matches(value)
    fun request(request: TargetOperationIntentRequest) {
        require(request.serializedSize <= 36 * 1024)
        when (request.actionCase) {
            TargetOperationIntentRequest.ActionCase.READ -> require(request.read)
            TargetOperationIntentRequest.ActionCase.CREATE -> {
                require(revision(request.create.expectedRevision) && request.create.hasIntent())
                intent(request.create.intent)
            }
            TargetOperationIntentRequest.ActionCase.DELETE -> require(revision(request.delete.expectedRevision) &&
                request.delete.expectedRevision != AndroidTargetOperationIntentStore.EMPTY_REVISION &&
                intentID(request.delete.expectedIntentId) && hash(request.delete.expectedIntentSha256))
            else -> throw IllegalArgumentException("missing target intent action")
        }
    }
    fun snapshot(snapshot: TargetOperationIntentSnapshot) {
        require(revision(snapshot.revision) && (!snapshot.hasIntent() || snapshot.revision != AndroidTargetOperationIntentStore.EMPTY_REVISION))
        if (snapshot.hasIntent()) intent(snapshot.intent)
    }
    fun response(request: TargetOperationIntentRequest, response: TargetOperationIntentResponse) {
        require(response.hasSnapshot())
        val snapshot = response.snapshot
        snapshot(snapshot)
        when (request.actionCase) {
            TargetOperationIntentRequest.ActionCase.READ -> Unit
            TargetOperationIntentRequest.ActionCase.CREATE -> require(snapshot.hasIntent() &&
                snapshot.intent == request.create.intent && snapshot.revision != request.create.expectedRevision)
            TargetOperationIntentRequest.ActionCase.DELETE -> require(!snapshot.hasIntent() &&
                snapshot.revision != request.delete.expectedRevision && snapshot.revision != AndroidTargetOperationIntentStore.EMPTY_REVISION)
            else -> throw IllegalArgumentException("missing target intent action")
        }
    }
    fun intent(intent: TargetOperationIntent) {
        val scopedTemporary = intent.hasTemporaryRouteApply() && intent.temporaryRouteApply.hasReviewedScopedContext() ||
            intent.hasTemporaryRouteRevoke() && intent.temporaryRouteRevoke.hasReviewedScopedContext()
        require(intentID(intent.intentId) && intent.createdUnixMs > 0 && intent.serializedSize <= (if (scopedTemporary || intent.hasPersistentRepairApply() || intent.hasPersistentRepairRevoke() || intent.hasPersistentRepairEnabled() || intent.hasProfileRepairInputDelete() || intent.hasEnhancementGrantConfirm() || intent.hasEnhancementGrantRevoke()) 32 else 12) * 1024)
        require(intent.profileDisplayName.toByteArray(Charsets.UTF_8).size <= 160 &&
            intent.profileDisplayName == intent.profileDisplayName.trim() && intent.profileDisplayName.none(Char::isISOControl))
        when (intent.commandCase) {
            TargetOperationIntent.CommandCase.TARGET_TRANSFER_CONTROL -> {
                val value = intent.targetTransferControl
                require(value.hasCommand() && value.hasMutationRef())
                val command = ExecuteRequest.newBuilder().setSetRuntimeTargetTransferPaused(value.command).build()
                AndroidRuntimeTargetTransferControlValidation.request(command)
                mutation(intent, command, value.mutationRef)
            }
            TargetOperationIntent.CommandCase.ENHANCEMENT_GRANT_CONFIRM -> {
                val value = intent.enhancementGrantConfirm
                require(value.hasCommand() && value.hasMutationRef() && value.hasReviewed())
                val command = ExecuteRequest.newBuilder().setConfirmEnhancementGrant(value.command).build()
                AndroidEnhancementGrantValidation.request(command)
                AndroidEnhancementGrantValidation.frozenReview(value.reviewed)
                require(value.reviewed.profileId==value.command.profileId && value.reviewed.reviewId==value.command.reviewId &&
                    value.reviewed.reviewSha256==value.command.reviewSha256 && value.reviewed.collectionRevision==value.command.expectedCollectionRevision &&
                    value.reviewed.slotRevision==value.command.expectedSlotRevision)
                mutation(intent, command, value.mutationRef)
            }
            TargetOperationIntent.CommandCase.ENHANCEMENT_GRANT_REVOKE -> {
                val value = intent.enhancementGrantRevoke
                require(value.hasCommand() && value.hasMutationRef() && value.hasReviewedRecord())
                val command = ExecuteRequest.newBuilder().setRevokeEnhancementGrant(value.command).build()
                AndroidEnhancementGrantValidation.request(command)
                AndroidEnhancementGrantValidation.frozenRecord(value.reviewedRecord)
                // The command and its exact mutation ref bind the local owner and slot.
                // An imported record keeps its immutable original source when revoked.
                require(value.reviewedRecord.recordId==value.command.recordId &&
                    value.reviewedRecord.revision==value.command.expectedRecordRevision && value.reviewedRecord.identitySha256==value.command.expectedRecordSha256)
                mutation(intent, command, value.mutationRef)
            }
            TargetOperationIntent.CommandCase.ENHANCEMENT_CACHE_CLEAR -> {
                val value = intent.enhancementCacheClear
                require(value.hasCommand() && value.hasMutationRef())
                val command = ExecuteRequest.newBuilder().setClearRuntimeEnhancementTargetCache(value.command).build()
                AndroidEnhancementTargetCacheValidation.request(command)
                mutation(intent, command, value.mutationRef)
            }
            TargetOperationIntent.CommandCase.ENHANCEMENT_CACHE_RESTORE -> {
                val value = intent.enhancementCacheRestore
                require(value.hasCommand() && value.hasMutationRef())
                val command = ExecuteRequest.newBuilder().setRestoreRuntimeEnhancementTargetCache(value.command).build()
                AndroidEnhancementTargetCacheValidation.request(command)
                mutation(intent, command, value.mutationRef)
            }
            TargetOperationIntent.CommandCase.PROFILE_REPAIR_INPUT_DELETE -> {
                val v=intent.profileRepairInputDelete
                AndroidProfileRepairInputValidation.pending(v)
                val command=ExecuteRequest.newBuilder().setDeleteProfileRepairInput(v.command).build()
                mutation(intent,command,v.mutationRef)
            }
            TargetOperationIntent.CommandCase.CLEAR -> {
                val clear = intent.clear
                require(clear.hasCommand() && clear.hasMutationRef())
                val command = ExecuteRequest.newBuilder().setClearRuntimeTargetEvidence(clear.command).build()
                AndroidRuntimeTargetValidation.request(command)
                mutation(intent, command, clear.mutationRef)
            }
            TargetOperationIntent.CommandCase.PERSISTENT_REPAIR_APPLY -> {
                val v=intent.persistentRepairApply
                require(v.hasCommand() && v.hasMutationRef() && v.hasReviewed()!=v.hasScoped())
                val command=ExecuteRequest.newBuilder().setApplyRuntimePersistentRepair(v.command).build()
                if(v.hasScoped()) {
                    AndroidRuntimePersistentRepairValidation.request(command)
                    AndroidScopedPersistentRepairValidation.review(v.scoped,v.command.profileId)
                    AndroidRuntimePersistentRepairValidation.pendingPriority(v.potentialPriorityChangesList)
                    require(!v.scoped.scopeExpanded || v.command.acknowledgeExpandedScope)
                } else {
                    AndroidRuntimePersistentRepairValidation.historicalPendingRequest(command)
                    AndroidRuntimePersistentRepairValidation.review(v.reviewed,v.command.profileId)
                    AndroidRuntimePersistentRepairValidation.pendingPriority(v.potentialPriorityChangesList)
                    require(v.potentialPriorityChangesList.none { it.hasScoped() })
                    require(!v.reviewed.scopeExpanded || v.command.acknowledgeExpandedScope)
                }
                require(v.potentialPriorityChangesCount==0 || v.command.acknowledgePriority)
                mutation(intent,command,v.mutationRef,historicalPersistent=!v.hasScoped())
            }
            TargetOperationIntent.CommandCase.PERSISTENT_REPAIR_ENABLED -> {
                val v=intent.persistentRepairEnabled
                require(v.hasCommand() && v.hasMutationRef() && v.hasReviewed()!=v.hasScoped())
                val command=ExecuteRequest.newBuilder().setSetRuntimePersistentRepairEnabled(v.command).build()
                AndroidRuntimePersistentRepairValidation.request(command)
                if(v.hasScoped()) {
                    AndroidScopedPersistentRepairValidation.review(v.scoped,v.command.profileId)
                    require(v.command.expectedConfigurationRevision==v.scoped.configurationRevision)
                } else {
                    AndroidRuntimePersistentRepairValidation.review(v.reviewed,v.command.profileId)
                    require(v.command.expectedConfigurationRevision==v.reviewed.configurationRevision)
                }
                mutation(intent,command,v.mutationRef,historicalPersistent=!v.hasScoped())
            }
            TargetOperationIntent.CommandCase.PERSISTENT_REPAIR_REVOKE -> {
                val v=intent.persistentRepairRevoke
                require(v.hasCommand() && v.hasMutationRef() && v.hasReviewed()!=v.hasScoped())
                val command=ExecuteRequest.newBuilder().setRevokeRuntimePersistentRepair(v.command).build()
                AndroidRuntimePersistentRepairValidation.request(command)
                if(v.hasScoped()) AndroidScopedPersistentRepairValidation.review(v.scoped,v.command.profileId)
                else AndroidRuntimePersistentRepairValidation.review(v.reviewed,v.command.profileId)
                mutation(intent,command,v.mutationRef,historicalPersistent=!v.hasScoped())
            }
            TargetOperationIntent.CommandCase.TEMPORARY_ROUTE_APPLY -> {
                val value = intent.temporaryRouteApply
                require(value.hasCommand() && value.hasMutationRef() &&
                    value.reviewedDurationSeconds in setOf(300, 900, 1800))
                val command = ExecuteRequest.newBuilder().setApplyRuntimeTemporaryTargetRoute(value.command).build()
                AndroidRuntimeTemporaryTargetValidation.request(command)
                if (value.hasReviewedScopedContext()) {
                    require(!value.hasReviewedScope() && !value.hasReviewedPath())
                    AndroidScopedTemporaryTargetValidation.reviewedContext(value.reviewedScopedContext, value.command.profileId)
                } else {
                    require(value.hasReviewedScope() && value.hasReviewedPath())
                    AndroidRuntimeTemporaryTargetValidation.scope(value.reviewedScope)
                    AndroidRuntimeTemporaryTargetValidation.path(value.reviewedPath)
                }
                mutation(intent, command, value.mutationRef)
            }
            TargetOperationIntent.CommandCase.TEMPORARY_ROUTE_REVOKE -> {
                val value = intent.temporaryRouteRevoke
                require(value.hasCommand() && value.hasMutationRef())
                val command = ExecuteRequest.newBuilder().setRevokeRuntimeTemporaryTargetRoute(value.command).build()
                AndroidRuntimeTemporaryTargetValidation.request(command)
                if (value.hasReviewedScopedContext()) {
                    require(!value.hasReviewedScope() && !value.hasReviewedPath())
                    AndroidScopedTemporaryTargetValidation.reviewedContext(value.reviewedScopedContext, value.command.profileId)
                } else {
                    require(value.hasReviewedScope() && value.hasReviewedPath())
                    AndroidRuntimeTemporaryTargetValidation.scope(value.reviewedScope)
                    AndroidRuntimeTemporaryTargetValidation.path(value.reviewedPath)
                }
                mutation(intent, command, value.mutationRef)
            }
            TargetOperationIntent.CommandCase.VERIFICATION -> AndroidTargetVerificationCodec.validateRequest(
                VerifyRuntimeTargetRequest.newBuilder().setBegin(intent.verification).build(),
            )
            else -> throw IllegalArgumentException("missing frozen target command")
        }
    }
    private fun mutation(intent: TargetOperationIntent, command: ExecuteRequest, ref: MutationRef,historicalPersistent:Boolean=false) {
        val match = mutationPattern.matchEntire(ref.logicalId)
        val created = match?.groupValues?.get(1)?.toLongOrNull()
        val expires = match?.groupValues?.get(2)?.toLongOrNull()
        require(match != null && created != null && expires != null && created > 0 && expires > created &&
            expires - created <= 30L * 24 * 60 * 60 * 1000 && match.groupValues[3] != "0".repeat(32) &&
            created == ref.createdUnixMs && expires == ref.expiresUnixMs && intent.createdUnixMs == created &&
            ref.operation == command.operationCase.coreMutationOperation() &&
            ref.payloadFingerprint == (if(historicalPersistent) AndroidControlV1MutationCanonicalizer.canonicalizeHistoricalPersistent(command)
                else AndroidControlV1MutationCanonicalizer.canonicalize(command)).fingerprint)
    }

}
