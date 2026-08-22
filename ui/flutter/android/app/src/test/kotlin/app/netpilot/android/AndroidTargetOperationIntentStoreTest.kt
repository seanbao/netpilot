package app.netpilot.android

import app.netpilot.contract.v1.*
import java.io.File
import java.io.IOException
import java.net.URLClassLoader
import java.nio.ByteBuffer
import java.nio.channels.FileChannel
import java.nio.file.Files
import java.nio.file.StandardOpenOption
import java.util.concurrent.CountDownLatch
import java.util.concurrent.Executors
import java.util.concurrent.TimeUnit
import java.security.MessageDigest
import org.junit.Assert.*
import org.junit.Test

private const val intentTestNow = 1_800_000_000_000L
private fun intentDirectorySync(file: File) { FileChannel.open(file.toPath(), StandardOpenOption.READ).use { it.force(true) } }
private fun intentRead() = TargetOperationIntentRequest.newBuilder().setRead(true).build()
private fun intentCreate(revision: String, intent: TargetOperationIntent) = TargetOperationIntentRequest.newBuilder()
    .setCreate(CreateTargetOperationIntent.newBuilder().setExpectedRevision(revision).setIntent(intent)).build()
private fun intentDelete(snapshot: TargetOperationIntentSnapshot) = TargetOperationIntentRequest.newBuilder()
    .setDelete(DeleteTargetOperationIntent.newBuilder().setExpectedRevision(snapshot.revision)
        .setExpectedIntentId(snapshot.intent.intentId).setExpectedIntentSha256(AndroidTargetOperationIntentStore.intentSHA256(snapshot.intent))).build()
private fun intentStore(file: File, phase: (String) -> Unit = {}) = AndroidTargetOperationIntentStore(
    file, nowMs = { intentTestNow }, syncDirectory = ::intentDirectorySync, phase = phase,
)
private fun clearIntent(suffix: String = "a"): TargetOperationIntent {
    val command = ClearRuntimeTargetEvidenceRequest.newBuilder().setProfileId("profile-one")
        .setExpectedConfigurationRevision("sha256:" + "a".repeat(64)).setExpectedScopeIdentitySha256("sha256:" + "b".repeat(64))
        .setExpectedScopeEpoch(4).setExpectedTargetEpoch(5)
        .setTarget(RuntimeTargetIdentity.newBuilder().setKind("domain").setValue("example.test").setPort(443).setProtocol("tcp").setFamily("any")).build()
    val fingerprint = AndroidControlV1MutationCanonicalizer.canonicalize(ExecuteRequest.newBuilder().setClearRuntimeTargetEvidence(command).build()).fingerprint
    val expires = intentTestNow + 30L * 24 * 60 * 60 * 1000
    return TargetOperationIntent.newBuilder().setIntentId("toi1_" + suffix.repeat(32)).setCreatedUnixMs(intentTestNow).setProfileDisplayName("Test profile")
        .setClear(PendingTargetClearIntent.newBuilder().setCommand(command).setMutationRef(MutationRef.newBuilder()
            .setOperation(Operation.OPERATION_CLEAR_RUNTIME_TARGET_EVIDENCE).setLogicalId("m1:$intentTestNow:$expires:${suffix.repeat(32)}")
            .setCreatedUnixMs(intentTestNow).setExpiresUnixMs(expires).setPayloadFingerprint(fingerprint))).build()
}
private fun verificationIntent(): TargetOperationIntent = TargetOperationIntent.newBuilder()
    .setIntentId("toi1_" + "b".repeat(32)).setCreatedUnixMs(intentTestNow)
    .setVerification(RuntimeTargetVerificationBegin.newBuilder().setProfileId("profile-one")
        .setTarget(clearIntent().clear.command.target).addCandidateTags("DIRECT").setTimeoutMs(4000).setDeadlineUnixMs(intentTestNow + 4000)
        .setTicket(RuntimeTargetVerificationTicket.newBuilder().setVerificationId("verify:one")
            .setSource(AndroidDNSCaptureTest.source().toProto()).setRouteSnapshotSha256("sha256:" + "d".repeat(64)).setRouteSnapshotGeneration(4))).build()

private fun temporaryIntent(apply: Boolean): TargetOperationIntent {
    val original = clearIntent()
    val scope = RuntimeTemporaryTargetMatchScope.newBuilder().setExactTarget(original.clear.command.target)
    val path = PathRef.newBuilder().setType(PathType.PATH_TYPE_DIRECT)
    val execute = ExecuteRequest.newBuilder().also {
        if (apply) it.setApplyRuntimeTemporaryTargetRoute(ApplyRuntimeTemporaryTargetRouteRequest.newBuilder().setProfileId("profile-one")
            .setPreviewId("ttrp1:" + "a".repeat(32)).setPreviewSha256("sha256:" + "b".repeat(64)).setExpectedSlotRevision("sha256:" + "c".repeat(64)))
        else it.setRevokeRuntimeTemporaryTargetRoute(RevokeRuntimeTemporaryTargetRouteRequest.newBuilder().setProfileId("profile-one")
            .setRecordId("ttr1:" + "d".repeat(32)).setExpectedRecordRevision(-1L).setExpectedRecordSha256("sha256:" + "b".repeat(64))
            .setExpectedSlotRevision("sha256:" + "c".repeat(64)))
    }.build()
    val ref = original.clear.mutationRef.toBuilder().setOperation(execute.operationCase.coreMutationOperation())
        .setPayloadFingerprint(AndroidControlV1MutationCanonicalizer.canonicalize(execute).fingerprint)
    return original.toBuilder().clearClear().also {
        if (apply) it.setTemporaryRouteApply(PendingTemporaryTargetRouteApplyIntent.newBuilder().setCommand(execute.applyRuntimeTemporaryTargetRoute)
            .setMutationRef(ref).setReviewedScope(scope).setReviewedPath(path).setReviewedDurationSeconds(900))
        else it.setTemporaryRouteRevoke(PendingTemporaryTargetRouteRevokeIntent.newBuilder().setCommand(execute.revokeRuntimeTemporaryTargetRoute)
            .setMutationRef(ref).setReviewedScope(scope).setReviewedPath(path))
    }.build()
}

// Large reviewed metadata remains bounded. This is a store/transport fixture,
// not an actual native comparison or a grant of routing authority.
private fun persistentIntent(apply: Boolean, largest: Boolean = false): TargetOperationIntent {
    val hash = "sha256:" + "a".repeat(64)
    val base = clearIntent()
    val scope = RuntimePersistentRepairScope.newBuilder().addDomains("example.test").addAddressPrefixes("183.2.172.177/32")
    if (largest) {
        (0 until 15).map { "${"a".repeat(63)}.${"b".repeat(63)}.${"c".repeat(63)}.${it.toString().padStart(61,'d')}" }.forEach(scope::addDomains)
        (0 until 31).map { "2001:db8:aaaa:bbbb:cccc:dddd:eeee:${it.toString(16)}/128" }.forEach(scope::addAddressPrefixes)
        (0 until 8).map { "${"p".repeat(255)}$it" }.forEach(scope::addAddressProviders)
        val domains=scope.domainsList.sorted(); val prefixes=scope.addressPrefixesList.sorted()
        scope.clearDomains().addAllDomains(domains).clearAddressPrefixes().addAllAddressPrefixes(prefixes)
    }
    val review=RuntimePersistentRepairReview.newBuilder().setScope(scope)
        .setVerifiedTarget(base.clear.command.target.toBuilder().setFamily("ipv4")).setVerifiedAddress("183.2.172.177")
        .setProfileId(base.clear.command.profileId).setConfigurationRevision(hash).setSelectedPath("DIRECT")
        .setOriginalRuleIndex(0).setOriginalRuleFingerprint(hash).setSourceBindingSha256(hash).setSourceProposalIdentity(hash)
        .setFailureIdentity(hash).setComparisonIdentity(hash).setEvidenceKind("native_fixed_address_comparison").setVerifiedLayer("http")
        .setVerifiedAtUnixMs(intentTestNow-1000).setCreatedAtUnixMs(intentTestNow).setReviewUntilUnixMs(intentTestNow+30000)
        .setScopeExpanded(largest).setNewConnectionsOnly(true).setBusinessCompletion("unconfirmed").setIdentitySha256(hash)
    val command=ExecuteRequest.newBuilder().also {
        if(apply) it.setApplyRuntimePersistentRepair(ApplyRuntimePersistentRepairRequest.newBuilder().setProfileId(base.clear.command.profileId)
            .setPreviewId("prp1:"+"b".repeat(32)).setPreviewSha256(hash).setExpectedCollectionRevision(hash)
            .setAcknowledgeExpandedScope(largest).setAcknowledgePriority(largest))
        else it.setRevokeRuntimePersistentRepair(RevokeRuntimePersistentRepairRequest.newBuilder().setProfileId(base.clear.command.profileId)
            .setRecordId("prr1:"+"b".repeat(32)).setExpectedRecordRevision(-2L).setExpectedRecordSha256(hash).setExpectedCollectionRevision(hash))
    }.build()
    val ref=base.clear.mutationRef.toBuilder().setOperation(command.operationCase.coreMutationOperation())
        .setPayloadFingerprint(AndroidControlV1MutationCanonicalizer.canonicalizeHistoricalPersistent(command).fingerprint)
    return base.toBuilder().clearClear().also {
        if(apply) {
            val v=PendingPersistentRepairApplyIntent.newBuilder().setCommand(command.applyRuntimePersistentRepair).setMutationRef(ref).setReviewed(review)
            if(largest) (1..64).forEach { n -> v.addPotentialPriorityChanges(RuntimePersistentRepairPriorityChange.newBuilder()
                .setRecordId("prr1:"+n.toString(16).padStart(32,'0')).setRecordRevision(-1L).setRecordSha256(hash)) }
            it.setPersistentRepairApply(v)
        } else it.setPersistentRepairRevoke(PendingPersistentRepairRevokeIntent.newBuilder().setCommand(command.revokeRuntimePersistentRepair).setMutationRef(ref).setReviewed(review))
    }.build()
}

class AndroidTargetOperationIntentStoreTest {
    private fun file() = File(Files.createTempDirectory("target-intent-test").toFile(), "private/intent.pb")

    /** Production JVM writer bytes for independent parser tests, not UI/native/Android fsync proof. */
    @Test fun `production Store exports a complete original temporary intent lifecycle fixture`() {
        val explicit = System.getenv("NETPILOT_TARGET_REPAIR_STORE_FIXTURE_OUT")
        val output = if (explicit == null) Files.createTempDirectory("owned-target-store-fixture-").toFile() else File(explicit).also {
            check(it.isAbsolute && !it.exists()) { "explicit fixture output must be fresh and absolute" }
            check(it.mkdirs())
        }
        check(output.setReadable(false, false) && output.setWritable(false, false) && output.setExecutable(false, false))
        check(output.setReadable(true, true) && output.setWritable(true, true) && output.setExecutable(true, true))
        try {
            val pending = File(output, "private/intent.pb")
            val writer = intentStore(pending) // Same writer/hash/reopen logic; JVM FileChannel directory sync is explicit above.
            fun saved(name: String, bytes: ByteArray): String {
                check(name.matches(Regex("[a-z0-9_.-]+")))
                val destination = File(output, name)
                check(!destination.exists() && destination.createNewFile())
                check(destination.setReadable(false, false) && destination.setWritable(false, false))
                check(destination.setReadable(true, true) && destination.setWritable(true, true))
                java.io.FileOutputStream(destination).use { stream -> stream.write(bytes); stream.fd.sync() }
                val sha = MessageDigest.getInstance("SHA-256").digest(bytes).joinToString("") { "%02x".format(it.toInt() and 255) }
                return "{\"name\":\"$name\",\"sha256\":\"$sha\",\"bytes\":${bytes.size}}"
            }
            fun record(raw: ByteArray): TargetOperationIntentDiskRecord {
                assertTrue(raw.size in 41..40 * 1024)
                val header = ByteBuffer.wrap(raw)
                assertEquals(0x4e505431, header.int)
                assertEquals(raw.size - 40, header.int)
                val digest = ByteArray(32).also { header.get(it) }
                val body = raw.copyOfRange(40, raw.size)
                assertArrayEquals(MessageDigest.getInstance("SHA-256").digest(body), digest)
                return TargetOperationIntentDiskRecord.parseFrom(body)
            }
            val before = writer.execute(intentRead()).snapshot
            assertFalse(before.hasIntent()); assertFalse(pending.exists())
            val beforeRef = saved("before-snapshot.pb", before.toByteArray())
            val typed = mutableListOf<String>(); val captures = mutableListOf<String>()
            val expires = intentTestNow + 30L * 24 * 60 * 60 * 1000
            val apply = temporaryIntent(true).toBuilder().setIntentId("toi1_${"c".repeat(32)}").apply {
                setTemporaryRouteApply(temporaryRouteApply.toBuilder().setMutationRef(temporaryRouteApply.mutationRef.toBuilder()
                    .setLogicalId("m1:$intentTestNow:$expires:${"c".repeat(32)}")))
            }.build()
            val revoke = temporaryIntent(false).toBuilder().setIntentId("toi1_${"d".repeat(32)}").apply {
                setTemporaryRouteRevoke(temporaryRouteRevoke.toBuilder().setMutationRef(temporaryRouteRevoke.mutationRef.toBuilder()
                    .setLogicalId("m1:$intentTestNow:$expires:${"d".repeat(32)}")))
            }.build()
            for ((phase, intent) in listOf(verificationIntent(), apply, revoke).withIndex()) {
                val baseline = writer.execute(intentRead()).snapshot
                val created = writer.execute(intentCreate(baseline.revision, intent)).snapshot
                val independent = intentStore(pending).execute(intentRead()).snapshot
                assertEquals(created, independent)
                val originalTyped = independent.intent.toByteArray()
                typed += saved("typed-$phase-intent.pb", originalTyped)
                val createRaw = pending.readBytes()
                assertEquals(independent.intent, record(createRaw).snapshot.intent)
                captures += saved("capture-${2 * phase}.pb", createRaw)
                val deleted = writer.execute(intentDelete(independent)).snapshot
                assertFalse(deleted.hasIntent())
                val deleteRaw = pending.readBytes()
                assertEquals(AndroidTargetOperationIntentStore.intentSHA256(independent.intent), record(deleteRaw).deletedIntentSha256)
                assertEquals(independent.revision, record(deleteRaw).previousRevision)
                assertEquals(deleted, intentStore(pending).execute(intentRead()).snapshot)
                captures += saved("capture-${2 * phase + 1}.pb", deleteRaw)
            }
            assertEquals(6, captures.size); assertEquals(3, typed.size)
            val final = writer.execute(intentRead()).snapshot
            val afterRef = saved("after-snapshot.pb", final.toByteArray())
            val afterFile = saved("after-disk.pb", pending.readBytes())
            val manifest = """{"schema":"netpilot.production-jvm-intent-store-serialization-fixture.v1","mode":"temporary_ui","profileId":"profile-one","target":{"kind":"domain","value":"example.test","port":443,"protocol":"tcp","family":"any"},"fixtureScope":"historical temporary metadata through the actual Store writer; no execution authority","typedOriginalOrigin":"independent-production-store-read","captureOrigin":"original-production-store-disk-envelope","controlSchemaFingerprint":"${SchemaMetadata.SCHEMA_FINGERPRINT}","beforeSnapshot":$beforeRef,"beforeFile":null,"typedIntents":[${typed.joinToString(",")}],"captures":[${captures.joinToString(",")}],"afterSnapshot":$afterRef,"afterFile":$afterFile,"androidDeviceFsyncProved":false,"nativeOrUiProved":false,"wholeRetentionPassed":false}"""
            saved("manifest.json", manifest.toByteArray(Charsets.UTF_8))
        } finally {
            if (explicit == null) check(output.deleteRecursively())
        }
    }

    @Test fun `scoped temporary display survives disk reopen without creating legacy path or renewing command`() {
        // Decode historical real Core provenance, not a current capability.
        val source = requireNotNull(javaClass.getResourceAsStream("/scoped_temporary_target_core_current/saved-native-unavailable.response.pb"))
            .use { ResponseEnvelope.parseFrom(it.readBytes()) }.execute.readRuntimeTemporaryTargetRoute.recordsList.single().scoped.source
        for (apply in listOf(true, false)) {
            val execute = ExecuteRequest.newBuilder().also {
                if (apply) it.setApplyRuntimeTemporaryTargetRoute(ApplyRuntimeTemporaryTargetRouteRequest.newBuilder()
                    .setProfileId(source.grant.profileId).setPreviewId("ttrp1:" + "a".repeat(32))
                    .setPreviewSha256("sha256:" + "b".repeat(64)).setExpectedSlotRevision("sha256:" + "c".repeat(64)))
                else it.setRevokeRuntimeTemporaryTargetRoute(RevokeRuntimeTemporaryTargetRouteRequest.newBuilder()
                    .setProfileId(source.grant.profileId).setRecordId("ttr1:" + "d".repeat(32)).setExpectedRecordRevision(-1L)
                    .setExpectedRecordSha256("sha256:" + "b".repeat(64)).setExpectedSlotRevision("sha256:" + "c".repeat(64)))
            }.build()
            val base = clearIntent()
            val ref = base.clear.mutationRef.toBuilder().setOperation(execute.operationCase.coreMutationOperation())
                .setPayloadFingerprint(AndroidControlV1MutationCanonicalizer.canonicalize(execute).fingerprint)
            val intent = base.toBuilder().clearClear().also {
                if (apply) it.setTemporaryRouteApply(PendingTemporaryTargetRouteApplyIntent.newBuilder()
                    .setCommand(execute.applyRuntimeTemporaryTargetRoute).setMutationRef(ref).setReviewedScopedContext(source).setReviewedDurationSeconds(900))
                else it.setTemporaryRouteRevoke(PendingTemporaryTargetRouteRevokeIntent.newBuilder()
                    .setCommand(execute.revokeRuntimeTemporaryTargetRoute).setMutationRef(ref).setReviewedScopedContext(source))
            }.build()
            val destination = file()
            val store = intentStore(destination)
            val request = intentCreate(store.execute(intentRead()).snapshot.revision, intent)
            val saved = store.execute(request).snapshot
            assertEquals(saved, intentStore(destination).execute(intentRead()).snapshot)
            assertEquals(saved, intentStore(destination).execute(request).snapshot)
            assertEquals(intent, saved.intent)
            val restored = if (apply) saved.intent.temporaryRouteApply.reviewedScopedContext else saved.intent.temporaryRouteRevoke.reviewedScopedContext
            assertEquals(source, restored)
            assertFalse(if (apply) saved.intent.temporaryRouteApply.hasReviewedPath() else saved.intent.temporaryRouteRevoke.hasReviewedPath())
            val mixed = intent.toBuilder().also {
                if (apply) it.setTemporaryRouteApply(intent.temporaryRouteApply.toBuilder().setReviewedPath(PathRef.newBuilder().setType(PathType.PATH_TYPE_DIRECT)))
                else it.setTemporaryRouteRevoke(intent.temporaryRouteRevoke.toBuilder().setReviewedScope(RuntimeTemporaryTargetMatchScope.newBuilder().setExactTarget(source.target)))
            }.build()
            assertThrows(IllegalArgumentException::class.java) { AndroidTargetOperationIntentValidation.intent(mixed) }
            val unrelated = intent.toBuilder().also {
                val wrong = source.toBuilder().setGrant(source.grant.toBuilder().setProfileId("another-profile"))
                if (apply) it.setTemporaryRouteApply(intent.temporaryRouteApply.toBuilder().setReviewedScopedContext(wrong))
                else it.setTemporaryRouteRevoke(intent.temporaryRouteRevoke.toBuilder().setReviewedScopedContext(wrong))
            }.build()
            assertThrows(AndroidControlV1ProviderDataException::class.java) { AndroidTargetOperationIntentValidation.intent(unrelated) }
            assertEquals(saved, intentStore(destination).execute(intentRead()).snapshot)
            assertFalse(intentStore(destination).execute(intentDelete(saved)).snapshot.hasIntent())
        }
    }

    @Test fun `cache clear and restore survive storage reopen with frozen exact commands and references`() {
        val base = clearIntent()
        val hash = "sha256:" + "a".repeat(64)
        for (restore in listOf(false, true)) {
            val execute = ExecuteRequest.newBuilder().also {
                if (restore) it.setRestoreRuntimeEnhancementTargetCache(
                    RestoreRuntimeEnhancementTargetCacheRequest.newBuilder().setProfileId("profile-one")
                        .setExpectedCacheRevision(hash).setSnapshotId(hash))
                else it.setClearRuntimeEnhancementTargetCache(
                    ClearRuntimeEnhancementTargetCacheRequest.newBuilder().setProfileId("profile-one")
                        .setExpectedCacheRevision(hash).setTarget(base.clear.command.target))
            }.build()
            val ref = base.clear.mutationRef.toBuilder().setOperation(execute.operationCase.coreMutationOperation())
                .setPayloadFingerprint(AndroidControlV1MutationCanonicalizer.canonicalize(execute).fingerprint)
            val original = base.toBuilder().clearClear().also {
                if (restore) it.setEnhancementCacheRestore(PendingEnhancementTargetCacheRestoreIntent.newBuilder()
                    .setCommand(execute.restoreRuntimeEnhancementTargetCache).setMutationRef(ref))
                else it.setEnhancementCacheClear(PendingEnhancementTargetCacheClearIntent.newBuilder()
                    .setCommand(execute.clearRuntimeEnhancementTargetCache).setMutationRef(ref))
            }.build()
            val changed = original.toBuilder().also {
                if (restore) it.setEnhancementCacheRestore(original.enhancementCacheRestore.toBuilder()
                    .setCommand(original.enhancementCacheRestore.command.toBuilder().setSnapshotId("sha256:" + "b".repeat(64))))
                else it.setEnhancementCacheClear(original.enhancementCacheClear.toBuilder()
                    .setCommand(original.enhancementCacheClear.command.toBuilder().setExpectedCacheRevision("sha256:" + "b".repeat(64))))
            }.build()
            assertThrows(IllegalArgumentException::class.java) { AndroidTargetOperationIntentValidation.intent(changed) }
            val disk = file()
            val store = intentStore(disk)
            val create = intentCreate(store.execute(intentRead()).snapshot.revision, original)
            val saved = store.execute(create).snapshot
            assertEquals(original, saved.intent)
            assertEquals(saved, intentStore(disk).execute(intentRead()).snapshot)
            assertEquals(saved, intentStore(disk).execute(create).snapshot)
            val deleted = intentStore(disk).execute(intentDelete(saved)).snapshot
            assertFalse(deleted.hasIntent())
            assertThrows(TargetIntentConflict::class.java) { intentStore(disk).execute(create) }
        }
    }

    @Test fun `persistent save and revoke restore exact reviewed metadata with compact maximum priority set`() {
        for(original in listOf(persistentIntent(true),persistentIntent(false),persistentIntent(true,true))) {
            val file=file(); val store=intentStore(file)
            val create=intentCreate(store.execute(intentRead()).snapshot.revision,original)
            AndroidTargetOperationIntentValidation.request(create)
            val saved=store.execute(create).snapshot
            assertEquals(original,saved.intent)
            assertEquals(saved,intentStore(file).execute(intentRead()).snapshot)
            assertEquals(saved,intentStore(file).execute(create).snapshot)
            if(original.hasPersistentRepairApply() && original.persistentRepairApply.potentialPriorityChangesCount==64) {
                assertTrue(original.serializedSize>12*1024)
                assertTrue(original.serializedSize<=32*1024)
                assertTrue(create.serializedSize<=36*1024)
                assertTrue(file.length()<=40*1024)
                val withFullScope=original.toBuilder().setPersistentRepairApply(original.persistentRepairApply.toBuilder()
                    .setPotentialPriorityChanges(0,original.persistentRepairApply.getPotentialPriorityChanges(0).toBuilder().setScope(original.persistentRepairApply.reviewed.scope))).build()
                assertThrows(AndroidControlV1ProviderDataException::class.java) { AndroidTargetOperationIntentValidation.intent(withFullScope) }
            }
            val deleted=intentStore(file).execute(intentDelete(saved)).snapshot
            assertFalse(deleted.hasIntent())
            assertThrows(TargetIntentConflict::class.java) { intentStore(file).execute(create) }
            assertEquals(deleted,intentStore(file).execute(intentRead()).snapshot)
        }
    }

    @Test fun `persistent missing acknowledgements or altered frozen command cannot be recovered`() {
        val original=persistentIntent(true,true)
        for(change in listOf(
            original.persistentRepairApply.toBuilder().setCommand(original.persistentRepairApply.command.toBuilder().clearAcknowledgePriority()),
            original.persistentRepairApply.toBuilder().setCommand(original.persistentRepairApply.command.toBuilder().setExpectedCollectionRevision("sha256:"+"f".repeat(64))),
            original.persistentRepairApply.toBuilder().setCommand(original.persistentRepairApply.command.toBuilder().setAcknowledgeExpandedScope(false))
        )) {
            assertThrows(Exception::class.java) { AndroidTargetOperationIntentValidation.intent(original.toBuilder().setPersistentRepairApply(change).build()) }
        }
    }

    @Test fun `temporary frozen operations survive restart and reject altered receipt or reviewed context`() {
        for (original in listOf(temporaryIntent(true), temporaryIntent(false))) {
            val file = file(); val store = intentStore(file)
            val create = intentCreate(store.execute(intentRead()).snapshot.revision, original)
            val saved = store.execute(create).snapshot
            assertEquals(saved, intentStore(file).execute(intentRead()).snapshot)
            assertEquals(saved, intentStore(file).execute(create).snapshot)
            val changed = original.toBuilder().also {
                if (original.hasTemporaryRouteApply()) it.setTemporaryRouteApply(original.temporaryRouteApply.toBuilder()
                    .setCommand(original.temporaryRouteApply.command.toBuilder().setPreviewSha256("sha256:" + "e".repeat(64))))
                else it.setTemporaryRouteRevoke(original.temporaryRouteRevoke.toBuilder()
                    .setCommand(original.temporaryRouteRevoke.command.toBuilder().setExpectedRecordRevision(1)))
            }.build()
            assertThrows(IllegalArgumentException::class.java) { AndroidTargetOperationIntentValidation.intent(changed) }
            val unreviewed = original.toBuilder().also {
                if (original.hasTemporaryRouteApply()) it.setTemporaryRouteApply(original.temporaryRouteApply.toBuilder().clearReviewedScope())
                else it.setTemporaryRouteRevoke(original.temporaryRouteRevoke.toBuilder().clearReviewedPath())
            }.build()
            assertThrows(IllegalArgumentException::class.java) { AndroidTargetOperationIntentValidation.intent(unreviewed) }
            assertEquals(saved, intentStore(file).execute(intentRead()).snapshot)
            assertFalse(intentStore(file).execute(intentDelete(saved)).snapshot.hasIntent())
        }
    }

    @Test fun `global intent survives instances and identical create never replaces bytes`() {
        val file = file(); val store = intentStore(file)
        val empty = store.execute(intentRead()).snapshot
        assertEquals(AndroidTargetOperationIntentStore.EMPTY_REVISION, empty.revision)
        assertFalse(empty.hasIntent())
        val original = clearIntent(); val request = intentCreate(empty.revision, original)
        val saved = store.execute(request).snapshot; val bytes = file.readBytes()
        assertEquals(saved, intentStore(file).execute(intentRead()).snapshot)
        assertEquals(saved, intentStore(file).execute(request).snapshot)
        assertArrayEquals(bytes, file.readBytes())
        assertThrows(TargetIntentConflict::class.java) { intentStore(file).execute(intentCreate(saved.revision, original)) }
        assertThrows(TargetIntentConflict::class.java) { store.execute(intentCreate(empty.revision, verificationIntent())) }
        assertEquals(original, store.execute(intentRead()).snapshot.intent)
    }

    @Test fun `exact conditional deletion leaves tombstone and old requests cannot erase or resurrect new work`() {
        val file = file(); val store = intentStore(file)
        val oldCreate = intentCreate(store.execute(intentRead()).snapshot.revision, clearIntent())
        val old = store.execute(oldCreate).snapshot
        val delete = intentDelete(old)
        val empty = store.execute(delete).snapshot
        assertFalse(empty.hasIntent()); assertNotEquals(old.revision, empty.revision)
        assertEquals(empty, intentStore(file).execute(delete).snapshot)
        assertThrows(TargetIntentConflict::class.java) { store.execute(oldCreate) }
        val newer = store.execute(intentCreate(empty.revision, verificationIntent())).snapshot
        assertThrows(TargetIntentConflict::class.java) { intentStore(file).execute(delete) }
        assertThrows(TargetIntentConflict::class.java) { store.execute(intentDelete(newer).toBuilder()
            .setDelete(intentDelete(newer).delete.toBuilder().setExpectedIntentSha256("sha256:" + "0".repeat(64))).build()) }
        assertEquals(newer, store.execute(intentRead()).snapshot)
    }

    @Test fun `mutable builders cannot change persisted clear command or verification ticket`() {
        for (original in listOf(clearIntent(), verificationIntent(), temporaryIntent(true), temporaryIntent(false))) {
            val store = intentStore(file())
            val builder = original.toBuilder()
            val snapshot = store.execute(intentCreate(store.execute(intentRead()).snapshot.revision, builder.build())).snapshot
            builder.setProfileDisplayName("changed")
            snapshot.toBuilder().setIntent(builder)
            assertEquals(original, store.execute(intentRead()).snapshot.intent)
        }
    }

    @Test fun `CAS contention across separate instances admits exactly one create`() {
        val file = file(); val empty = intentStore(file).execute(intentRead()).snapshot.revision
        val workers = Executors.newFixedThreadPool(8); val ready = CountDownLatch(8); val start = CountDownLatch(1)
        try {
            val results = (1..8).map { n -> workers.submit<Boolean> {
                ready.countDown(); check(start.await(5, TimeUnit.SECONDS))
                try { intentStore(file).execute(intentCreate(empty, clearIntent(n.toString()))); true }
                catch (_: TargetIntentConflict) { false }
            } }
            assertTrue(ready.await(5, TimeUnit.SECONDS)); start.countDown()
            assertEquals(1, results.count { it.get(10, TimeUnit.SECONDS) })
            assertTrue(intentStore(file).execute(intentRead()).snapshot.hasIntent())
        } finally { workers.shutdownNow() }
    }

    @Test fun `pre-rename disk failures cannot publish a pending operation`() {
        for (point in listOf("before_write", "before_file_sync", "before_rename")) {
            val file = file(); val empty = intentStore(file).execute(intentRead()).snapshot
            val failed = intentStore(file) { if (it == point) throw IOException("injected") }
            assertThrows(TargetIntentStorageFailure::class.java) { failed.execute(intentCreate(empty.revision, clearIntent())) }
            assertEquals(empty, intentStore(file).execute(intentRead()).snapshot)
        }
    }

    @Test fun `uncertain post-rename failure reloads the committed exact intent without another write`() {
        val file = file(); val empty = intentStore(file).execute(intentRead()).snapshot
        val request = intentCreate(empty.revision, clearIntent())
        assertThrows(TargetIntentStorageFailure::class.java) { intentStore(file) {
            if (it == "after_rename") throw IOException("injected uncertain fsync")
        }.execute(request) }
        val reopened = intentStore(file)
        val visible = reopened.execute(intentRead()).snapshot
        assertEquals(request.create.intent, visible.intent)
        assertEquals(visible, reopened.execute(request).snapshot)
    }

    @Test fun `corrupt empty truncated checksum and directory failures block reads and writes`() {
        for (bytes in listOf(byteArrayOf(), ByteArray(40), byteArrayOf(1, 2, 3))) {
            val file = file(); requireNotNull(file.parentFile).mkdirs(); file.writeBytes(bytes)
            val store = intentStore(file)
            assertThrows(TargetIntentStorageFailure::class.java) { store.execute(intentRead()) }
            assertThrows(TargetIntentStorageFailure::class.java) { store.execute(intentCreate(AndroidTargetOperationIntentStore.EMPTY_REVISION, clearIntent())) }
            assertArrayEquals(bytes, file.readBytes())
        }
        val file = file(); val store = intentStore(file)
        store.execute(intentCreate(store.execute(intentRead()).snapshot.revision, clearIntent()))
        val corrupt = file.readBytes().also { it[it.lastIndex] = (it.last().toInt() xor 1).toByte() }; file.writeBytes(corrupt)
        assertThrows(TargetIntentStorageFailure::class.java) { store.execute(intentRead()) }
        val directory = file(); directory.mkdirs()
        assertThrows(TargetIntentStorageFailure::class.java) { intentStore(directory).execute(intentRead()) }
    }

    @Test fun `fsync failure during reload cannot become an empty success`() {
        val file = file(); val store = intentStore(file)
        store.execute(intentCreate(store.execute(intentRead()).snapshot.revision, clearIntent()))
        val failed = AndroidTargetOperationIntentStore(file, syncDirectory = { throw IOException("sync failed") })
        assertThrows(TargetIntentStorageFailure::class.java) { failed.execute(intentRead()) }
        assertTrue(store.execute(intentRead()).snapshot.hasIntent())
    }

    @Test fun `a future disk schema with a valid checksum fails closed instead of resetting`() {
        val file = file(); val store = intentStore(file)
        val saved = store.execute(intentCreate(store.execute(intentRead()).snapshot.revision, clearIntent())).snapshot
        val payload = TargetOperationIntentDiskRecord.newBuilder().setSchemaVersion(2)
            .setSnapshot(saved).setPreviousRevision(AndroidTargetOperationIntentStore.EMPTY_REVISION).build().toByteArray()
        val bytes = ByteBuffer.allocate(40 + payload.size).putInt(0x4e505431).putInt(payload.size)
            .put(MessageDigest.getInstance("SHA-256").digest(payload)).put(payload).array()
        file.writeBytes(bytes)
        assertThrows(TargetIntentStorageFailure::class.java) { store.execute(intentRead()) }
        assertThrows(TargetIntentStorageFailure::class.java) { store.execute(intentDelete(saved)) }
        assertArrayEquals(bytes, file.readBytes())
    }

    @Test fun `the OS lock serializes competing creates from independent JVM processes`() {
        val file = file(); intentStore(file).execute(intentRead())
        val readyA = File(file.parentFile, "a-ready")
        val readyB = File(file.parentFile, "b-ready")
        val release = File(file.parentFile, "release")
        fun start(role: String, ready: File) = ProcessBuilder(javaExecutable(), "-cp", testClasspath(),
            TargetIntentContentionProcess::class.java.name, file.path, role, ready.path, release.path)
            .redirectErrorStream(true).start()
        fun awaitReady(marker: File) {
            val deadline = System.nanoTime() + TimeUnit.SECONDS.toNanos(15)
            while (!marker.exists() && System.nanoTime() < deadline) Thread.sleep(10)
            assertTrue("helper did not reach its barrier", marker.exists())
        }
        val a = start("a", readyA)
        var b: Process? = null
        try {
            awaitReady(readyA)
            b = start("b", readyB)
            awaitReady(readyB)
            // A is between load and rename while B has entered execute. A
            // JVM-only monitor would let B commit and then be overwritten.
            assertFalse("the second process escaped the OS lock", b.waitFor(300, TimeUnit.MILLISECONDS))
            release.writeText("continue")
            assertTrue(a.waitFor(15, TimeUnit.SECONDS)); assertEquals(0, a.exitValue())
            assertTrue(b.waitFor(15, TimeUnit.SECONDS)); assertEquals(24, b.exitValue())
            assertEquals(clearIntent("a"), intentStore(file).execute(intentRead()).snapshot.intent)
        } finally { release.writeText("continue"); a.destroyForcibly(); b?.destroyForcibly() }
    }

    @Test fun `altered command fingerprint oversized display and false read are rejected`() {
        val store = intentStore(file()); val revision = store.execute(intentRead()).snapshot.revision
        val original = clearIntent()
        val bad = listOf(original.toBuilder().setProfileDisplayName("x".repeat(161)).build(),
            original.toBuilder().setProfileDisplayName("bad\nlabel").build(),
            original.toBuilder().setClear(original.clear.toBuilder().setCommand(original.clear.command.toBuilder().setExpectedTargetEpoch(99))).build(),
            original.toBuilder().clearCommand().build())
        bad.forEach { assertThrows(IllegalArgumentException::class.java) { store.execute(intentCreate(revision, it)) } }
        assertThrows(IllegalArgumentException::class.java) { store.execute(TargetOperationIntentRequest.newBuilder().setRead(false).build()) }
        assertFalse(store.execute(intentRead()).snapshot.hasIntent())
    }

    @Test fun `expired native ticket remains restorable metadata and does not query or begin`() {
        val file = file(); val old = verificationIntent().toBuilder()
            .setVerification(verificationIntent().verification.toBuilder().setDeadlineUnixMs(1)).build()
        val store = intentStore(file)
        store.execute(intentCreate(store.execute(intentRead()).snapshot.revision, old))
        assertEquals(1L, intentStore(file).execute(intentRead()).snapshot.intent.verification.deadlineUnixMs)
    }

    @Test fun `real process crash around rename leaves old or complete new revision`() {
        for (point in listOf("before_rename", "after_rename")) {
            val file = file(); intentStore(file).execute(intentRead())
            val process = ProcessBuilder(javaExecutable(), "-cp", testClasspath(), TargetIntentCrashProcess::class.java.name,
                file.path, point).redirectErrorStream(true).start()
            assertTrue("crash helper did not exit", process.waitFor(20, TimeUnit.SECONDS))
            assertEquals("helper output: ${process.inputStream.bufferedReader().readText()}", 73, process.exitValue())
            val restored = intentStore(file).execute(intentRead()).snapshot
            assertEquals(point == "after_rename", restored.hasIntent())
            if (restored.hasIntent()) assertEquals(clearIntent(), restored.intent)
            if (point == "before_rename") {
                val staged = File(file.parentFile, ".${file.name}.pending")
                assertTrue(staged.isFile)
                // An abandoned staging slot is not a committed intent. A new
                // reviewed create may overwrite only that staging slot.
                val replacement = clearIntent("c")
                val saved = intentStore(file).execute(intentCreate(restored.revision, replacement)).snapshot
                assertEquals(replacement, saved.intent)
                assertFalse(staged.exists())
            }
        }
    }

    private fun javaExecutable() = File(System.getProperty("java.home"), "bin/java").path
    private fun testClasspath(): String {
        val paths = linkedSetOf<String>()
        paths.addAll(requireNotNull(System.getProperty("java.class.path")).split(File.pathSeparator))
        var loader: ClassLoader? = javaClass.classLoader
        while (loader != null) {
            if (loader is URLClassLoader) loader.urLs.forEach { paths.add(File(it.toURI()).path) }
            loader = loader.parent
        }
        return paths.joinToString(File.pathSeparator)
    }
}

/** Separate JVM proves recovery after process termination, not just reopening. */
object TargetIntentCrashProcess {
    @JvmStatic fun main(args: Array<String>) {
        val store = intentStore(File(args[0])) { if (it == args[1]) Runtime.getRuntime().halt(73) }
        store.execute(intentCreate(store.execute(intentRead()).snapshot.revision, clearIntent()))
        error("crash point was not reached")
    }
}

object TargetIntentContentionProcess {
    @JvmStatic fun main(args: Array<String>) {
        val role = args[1]; val ready = File(args[2]); val release = File(args[3])
        val store = intentStore(File(args[0])) {
            if (role == "a" && it == "before_write") {
                ready.writeText("lock held")
                val deadline = System.nanoTime() + TimeUnit.SECONDS.toNanos(15)
                while (!release.exists() && System.nanoTime() < deadline) Thread.sleep(10)
                check(release.exists())
            }
        }
        if (role == "b") ready.writeText("attempting execute")
        try { store.execute(intentCreate(AndroidTargetOperationIntentStore.EMPTY_REVISION, clearIntent(role))) }
        catch (_: TargetIntentConflict) { kotlin.system.exitProcess(24) }
    }
}

class AndroidTargetOperationIntentDispatcherTest {
    private fun dispatcher(provider: AndroidControlV1TargetOperationIntentOperations?) = AndroidControlV1Dispatcher(
        providers = AndroidControlV1ReadProviders(
            uiPreferences = AndroidUiPreferencesProvider { error("unexpected preference read") },
            notificationPermission = AndroidNotificationPermissionStatusProvider { error("unexpected permission read") },
            tunnelStatus = AndroidTunnelStatusProvider { error("intent store must not use current tunnel") },
            targetOperationIntents = provider,
        ), hostInfo = AndroidControlV1HostInfo("test", "test", 11), nowMs = { intentTestNow },
    )
    private fun envelope(id: String) = RequestEnvelope.newBuilder().setProtocolVersion(1)
        .setSchemaFingerprint(SchemaMetadata.SCHEMA_FINGERPRINT).setRequestId(id).setDeadlineUnixMs(intentTestNow + 5000)
    private fun exchange(dispatcher: AndroidControlV1Dispatcher, request: RequestEnvelope.Builder) =
        ResponseEnvelope.parseFrom(dispatcher.exchange(request.build().toByteArray()))
    private fun negotiate(dispatcher: AndroidControlV1Dispatcher) = exchange(dispatcher, envelope("intent-negotiate")
        .setNegotiate(NegotiateRequest.newBuilder().addSupportedProtocolVersions(1).setSchemaFingerprint(SchemaMetadata.SCHEMA_FINGERPRINT)
            .setClientName("netpilot-flutter").setClientVersion("test").setPlatform(Platform.PLATFORM_ANDROID)
            .addRequestedOperations(Operation.OPERATION_TARGET_OPERATION_INTENT)))
    private fun execute(dispatcher: AndroidControlV1Dispatcher, id: String, request: TargetOperationIntentRequest) =
        exchange(dispatcher, envelope(id).setExecute(ExecuteRequest.newBuilder().setTargetOperationIntent(request)))

    @Test fun `only an installed intent provider advertises the typed host capability`() {
        for (enabled in listOf(false, true)) {
            val dispatcher = dispatcher(if (enabled) AndroidControlV1TargetOperationIntentOperations { error("no provider invocation during negotiate") } else null)
            val capability = negotiate(dispatcher).negotiate.operationsList.single { it.operation == Operation.OPERATION_TARGET_OPERATION_INTENT }
            assertEquals(enabled, capability.enabled)
            assertEquals(OperationOwner.OPERATION_OWNER_PLATFORM_HOST, capability.owner)
            assertFalse(capability.mutationRefRequired)
            assertFalse(capability.cancellable)
            if (enabled) { assertEquals(40 * 1024, capability.maxRequestBytes); assertEquals(40 * 1024, capability.maxResponseBytes) }
            else assertEquals(ErrorCode.ERROR_CODE_UNSUPPORTED_OPERATION, execute(dispatcher, "disabled", intentRead()).error.code)
        }
    }

    @Test fun `typed wire read create and conditional delete reach only the durable private slot`() {
        val file = File(Files.createTempDirectory("intent-wire-test").toFile(), "private/intent.pb")
        val dispatcher = dispatcher(intentStore(file)); negotiate(dispatcher)
        val empty = execute(dispatcher, "read", intentRead()).execute.targetOperationIntent.snapshot
        val input = clearIntent()
        val saved = execute(dispatcher, "create", intentCreate(empty.revision, input)).execute.targetOperationIntent.snapshot
        assertEquals(input, saved.intent)
        val reopened = dispatcher(intentStore(file)); negotiate(reopened)
        assertEquals(saved, execute(reopened, "reload", intentRead()).execute.targetOperationIntent.snapshot)
        val conflict = execute(reopened, "other-create", intentCreate(empty.revision, verificationIntent()))
        assertEquals(ErrorCode.ERROR_CODE_FAILED_PRECONDITION, conflict.error.code)
        val removed = execute(reopened, "delete", intentDelete(saved))
        assertTrue(removed.hasExecute()); assertFalse(removed.execute.targetOperationIntent.snapshot.hasIntent())
        assertNotEquals(saved.revision, removed.execute.targetOperationIntent.snapshot.revision)
    }

    @Test fun `provider storage failure and malformed response cannot produce an empty success`() {
        val failed = dispatcher(AndroidControlV1TargetOperationIntentOperations { throw IOException("private-path-secret") })
        negotiate(failed)
        val unavailable = execute(failed, "unavailable", intentRead())
        assertEquals(ErrorCode.ERROR_CODE_UNAVAILABLE, unavailable.error.code)
        assertEquals(ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST, unavailable.error.origin)
        assertFalse(unavailable.toString().contains("private-path-secret"))
        val malformed = dispatcher(AndroidControlV1TargetOperationIntentOperations { TargetOperationIntentResponse.getDefaultInstance() })
        negotiate(malformed)
        assertTrue(execute(malformed, "missing-snapshot", intentRead()).hasError())
        val mismatched = dispatcher(AndroidControlV1TargetOperationIntentOperations {
            TargetOperationIntentResponse.newBuilder().setSnapshot(TargetOperationIntentSnapshot.newBuilder()
                .setRevision("pti1_" + "c".repeat(32)).setIntent(verificationIntent())).build()
        })
        negotiate(mismatched)
        assertTrue(execute(mismatched, "wrong-intent", intentCreate(AndroidTargetOperationIntentStore.EMPTY_REVISION, clearIntent())).hasError())
    }
}
