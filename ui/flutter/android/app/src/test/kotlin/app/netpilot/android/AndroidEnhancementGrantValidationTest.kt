package app.netpilot.android

import app.netpilot.contract.v1.*
import java.io.File
import java.nio.channels.FileChannel
import java.nio.file.Files
import java.nio.file.StandardOpenOption
import org.junit.Assert.*
import org.junit.Test

/** Binary boundary fixtures only. They cannot mint native consent or prove a VPN flow. */
class AndroidEnhancementGrantValidationTest {
    private val hash="sha256:"+"a".repeat(64)
    private val profile="profile-a"
    private val now=1_800_000_000_000L
    private fun confirm()=ExecuteRequest.newBuilder().setConfirmEnhancementGrant(ConfirmEnhancementGrantRequest.newBuilder()
        .setProfileId(profile).setReviewId("egrp1:"+"b".repeat(32)).setReviewSha256(hash).setExpectedSlotRevision(hash).setExpectedCollectionRevision(hash)).build()
    private fun version()=StateVersion.newBuilder().setLineage("s1:"+"a".repeat(32)).setGeneration(2).build()
    private fun storedRecord(sourceProfile:String=profile)=EnhancementGrantRecord.newBuilder()
        .setSchemaVersion(1).setRecordId("egr1:"+"b".repeat(32)).setRevision(2).setIdentitySha256(hash)
        .setSource(EnhancementGrantSource.newBuilder().setProfileId(sourceProfile).setContentSha256(hash).setConfigurationRevision(hash))
        .setScope(EnhancementGrantScope.newBuilder().setGroup(EnhancementGrantGroupBinding.newBuilder()
            .setName("Proxy").setSemanticSha256(hash).setMemberSetSha256(hash)))
        .setPermissions(EnhancementGrantPermissions.newBuilder().setWithinOriginalGroup(true)
            .setDirectToProxy(false).setProxyToDirect(false).setActiveProbe(false).setHedge(false))
        .setOrigin("explicit_review_confirm").setReviewSha256(hash).setCreatedAtUnixMs(now).build()
    private fun storedSlot(state:String,record:EnhancementGrantRecord=storedRecord())=EnhancementGrantSlot.newBuilder()
        .setProfileId(profile).setScopeSha256(hash).setRevision(3).setDesiredState(state)
        .setReason("portable_provenance_requires_rebind_review").setChangedAtUnixMs(now+1)
        .setRecord(record).setSlotRevision(hash).build()
    private fun checkStoredSlot(slot:EnhancementGrantSlot,responseProfile:String=profile):EnhancementGrantSlot {
        val command=ExecuteRequest.newBuilder().setReadEnhancementGrants(ReadEnhancementGrantsRequest.newBuilder().setProfileId(profile)).build()
        val envelope=RequestEnvelope.newBuilder().setProtocolVersion(1).setSchemaFingerprint(SchemaMetadata.SCHEMA_FINGERPRINT)
            .setRequestId("grant-read-1").setDeadlineUnixMs(now+5000).setExecute(command).build()
        val response=ReadEnhancementGrantsResponse.newBuilder().setProfileId(responseProfile).setSourceStateVersion(version())
            .setConfigurationRevision(hash).setCollectionRevision(hash).addSlots(slot).build()
        var calls=0
        val core=AndroidCoreControlV1RuntimeOperations({}, {raw ->
            calls++
            val forwarded=RequestEnvelope.parseFrom(raw)
            assertEquals(envelope,forwarded)
            ResponseEnvelope.newBuilder().setProtocolVersion(1).setSchemaFingerprint(SchemaMetadata.SCHEMA_FINGERPRINT)
                .setRequestId(forwarded.requestId).setCompletedUnixMs(now)
                .setExecute(ExecuteResponse.newBuilder().setReadEnhancementGrants(response)).build().toByteArray()
        }, {fail("reading restored grant metadata must not stage a mutation")})
        val result=core.execute(envelope).readEnhancementGrants
        assertEquals(1,calls)
        assertEquals(response,result)
        return result.getSlots(0)
    }
    private fun revokeIntent(record:EnhancementGrantRecord=storedRecord()):TargetOperationIntent {
        val command=ExecuteRequest.newBuilder().setRevokeEnhancementGrant(RevokeEnhancementGrantRequest.newBuilder()
            .setProfileId(profile).setRecordId(record.recordId).setExpectedRecordRevision(record.revision)
            .setExpectedRecordSha256(record.identitySha256).setExpectedSlotRevision(hash).setExpectedCollectionRevision(hash)).build()
        return TargetOperationIntent.newBuilder().setIntentId("toi1_"+"a".repeat(32)).setCreatedUnixMs(now)
            .setEnhancementGrantRevoke(PendingEnhancementGrantRevokeIntent.newBuilder().setCommand(command.revokeEnhancementGrant)
                .setMutationRef(request(command).mutationRef).setReviewedRecord(record)).build()
    }
    private fun request(command:ExecuteRequest):RequestEnvelope {
        val op=command.operationCase.coreMutationOperation()!!
        return RequestEnvelope.newBuilder().setProtocolVersion(1).setSchemaFingerprint(SchemaMetadata.SCHEMA_FINGERPRINT).setRequestId("grant-1").setDeadlineUnixMs(now+5000).setExecute(command)
            .setMutationRef(MutationRef.newBuilder().setLogicalId("m1:$now:${now+600000}:"+"a".repeat(32)).setOperation(op).setPayloadFingerprint(AndroidControlV1MutationCanonicalizer.canonicalize(command).fingerprint).setCreatedUnixMs(now).setExpiresUnixMs(now+600000)).build()
    }
    private fun reply(r:RequestEnvelope,profileID:String=profile):ByteArray {
        val receipt=MutationReceipt.newBuilder().setRef(r.mutationRef).setState(MutationState.MUTATION_STATE_COMMITTED).setStateVersion(version()).setTerminalUnixMs(now)
        val result=EnhancementGrantMutationResult.newBuilder().setProfileId(profileID).setRecordId("egr1:"+"c".repeat(32)).setRevision(2).setRecordSha256(hash).setSlotRevision(hash).setCollectionEpoch(2).setDesiredState("active")
        return ResponseEnvelope.newBuilder().setProtocolVersion(1).setSchemaFingerprint(SchemaMetadata.SCHEMA_FINGERPRINT).setRequestId(r.requestId).setCompletedUnixMs(now).setExecute(ExecuteResponse.newBuilder().setConfirmEnhancementGrant(EnhancementGrantMutationResponse.newBuilder().setMutation(receipt).setResult(result))).build().toByteArray()
    }
    @Test fun `strict current operations are mapped to the Core lane`() {
        assertEquals(Operation.OPERATION_READ_ENHANCEMENT_GRANT_CHOICES,ExecuteRequest.OperationCase.READ_ENHANCEMENT_GRANT_CHOICES.coreRuntimeOperation())
        assertEquals(Operation.OPERATION_PREVIEW_ENHANCEMENT_GRANT,ExecuteRequest.OperationCase.PREVIEW_ENHANCEMENT_GRANT.coreRuntimeOperation())
        assertEquals(Operation.OPERATION_CONFIRM_ENHANCEMENT_GRANT,ExecuteRequest.OperationCase.CONFIRM_ENHANCEMENT_GRANT.coreRuntimeOperation())
        assertEquals(Operation.OPERATION_REVOKE_ENHANCEMENT_GRANT,ExecuteRequest.OperationCase.REVOKE_ENHANCEMENT_GRANT.coreRuntimeOperation())
        assertEquals(Operation.OPERATION_READ_ENHANCEMENT_GRANTS,ExecuteRequest.OperationCase.READ_ENHANCEMENT_GRANTS.coreRuntimeOperation())
    }
    @Test fun `known inactive grant states retain original portable provenance when read`() {
        val record=storedRecord("original-profile")
        for(state in listOf("imported_pending_review","needs_review","revoked","expired")) {
            val slot=checkStoredSlot(storedSlot(state,record))
            assertEquals(profile,slot.profileId)
            assertEquals("original-profile",slot.record.source.profileId)
            assertEquals(record,slot.record)
        }
    }
    @Test fun `active grant requires the requested profile as its original source`() {
        checkStoredSlot(storedSlot("active"))
        assertThrows(AndroidControlV1ProviderDataException::class.java) {
            checkStoredSlot(storedSlot("active",storedRecord("original-profile")))
        }
    }
    @Test fun `unknown state foreign slot and malformed restored record remain rejected`() {
        val pending=storedSlot("imported_pending_review",storedRecord("original-profile"))
        for(bad in listOf(
            pending.toBuilder().setDesiredState("unknown").build(),
            pending.toBuilder().clearDesiredState().build(),
            pending.toBuilder().setProfileId("foreign-slot-owner").build(),
            pending.toBuilder().clearRecord().build(),
            pending.toBuilder().setRecord(pending.record.toBuilder().setSchemaVersion(2)).build(),
            pending.toBuilder().setRecord(pending.record.toBuilder().clearRecordId()).build(),
            pending.toBuilder().setRecord(pending.record.toBuilder().setRevision(0)).build(),
            pending.toBuilder().setRecord(pending.record.toBuilder().setIdentitySha256("invalid")).build(),
            pending.toBuilder().setRecord(pending.record.toBuilder().clearSource()).build(),
            pending.toBuilder().setRecord(pending.record.toBuilder().setSource(
                pending.record.source.toBuilder().clearProfileId())).build(),
            pending.toBuilder().setRecord(pending.record.toBuilder().clearScope()).build(),
            pending.toBuilder().setRecord(pending.record.toBuilder().clearPermissions()).build(),
            pending.toBuilder().setRecord(pending.record.toBuilder().setPermissions(
                pending.record.permissions.toBuilder().clearHedge())).build(),
            pending.toBuilder().setRecord(pending.record.toBuilder().setSource(
                pending.record.source.toBuilder().setContentSha256("invalid"))).build(),
        )) {
            assertThrows(AndroidControlV1ProviderDataException::class.java) {checkStoredSlot(bad)}
        }
        assertThrows(AndroidControlV1ProviderDataException::class.java) {
            checkStoredSlot(pending.toBuilder().setProfileId("other-profile").build(),"other-profile")
        }
    }
    @Test fun `Confirm canonical payload contains exact references and no new intent`() {
        val c=AndroidControlV1MutationCanonicalizer.canonicalize(confirm()).canonicalJSON
        assertEquals("{\"expected_collection_revision\":\"$hash\",\"expected_slot_revision\":\"$hash\",\"profile_id\":\"$profile\",\"review_id\":\"egrp1:${"b".repeat(32)}\",\"review_sha256\":\"$hash\"}",c)
        assertFalse(c.contains("permissions"))
    }
    @Test fun `Revoke preserves the unsigned record revision in canonical bytes`() {
        val command=ExecuteRequest.newBuilder().setRevokeEnhancementGrant(RevokeEnhancementGrantRequest.newBuilder().setProfileId(profile).setRecordId("egr1:"+"a".repeat(32)).setExpectedRecordRevision(-2L).setExpectedRecordSha256(hash).setExpectedSlotRevision(hash).setExpectedCollectionRevision(hash)).build()
        assertTrue(AndroidControlV1MutationCanonicalizer.canonicalize(command).canonicalJSON.contains("\"expected_record_revision\":18446744073709551614"))
    }
    @Test fun `missing independent permission is rejected before the JNI call`() {
        var calls=0
        val core=AndroidCoreControlV1RuntimeOperations({}, {calls++;byteArrayOf()}, {})
        val command=ExecuteRequest.newBuilder().setPreviewEnhancementGrant(PreviewEnhancementGrantRequest.newBuilder().setProfileId(profile).setExpectedStateVersion(version()).setExpectedConfigurationRevision(hash).setCatalogIdentitySha256(hash).setGroup(EnhancementGrantGroupReference.newBuilder().setGroupName("Proxy")).setPermissions(EnhancementGrantPermissionIntent.newBuilder().setWithinOriginalGroup(true))).build()
        val r=RequestEnvelope.newBuilder().setExecute(command).build()
        assertThrows(AndroidControlV1OperationException::class.java){core.execute(r)}
        assertEquals(0,calls)
    }
    @Test fun `typed committed Confirm stages one exact Host mutation consequence`() {
        val staged=mutableListOf<AndroidCommittedCoreMutation>()
        val core=AndroidCoreControlV1RuntimeOperations({}, {raw->reply(RequestEnvelope.parseFrom(raw))},staged::add)
        val r=request(confirm());val result=core.execute(r)
        assertTrue(result.hasConfirmEnhancementGrant())
        assertEquals(1,staged.size)
        assertEquals(Operation.OPERATION_CONFIRM_ENHANCEMENT_GRANT,staged.single().operation)
        assertEquals(profile,staged.single().profileID)
        assertEquals(r.mutationRef.logicalId,staged.single().ref.logicalID)
    }
    @Test fun `foreign profile result cannot refresh any Host route collection`() {
        var staged=0
        val core=AndroidCoreControlV1RuntimeOperations({}, {raw->reply(RequestEnvelope.parseFrom(raw),"other")},{staged++})
        assertThrows(AndroidControlV1ProviderDataException::class.java){core.execute(request(confirm()))}
        assertEquals(0,staged)
    }
    @Test fun `query replay projects historical desired receipt without claiming current`() {
        val r=request(confirm());val receipt=MutationReceipt.newBuilder().setRef(r.mutationRef).setState(MutationState.MUTATION_STATE_COMMITTED).setStateVersion(version()).setTerminalUnixMs(now)
        val result=EnhancementGrantMutationResult.newBuilder().setProfileId(profile).setRecordId("egr1:"+"a".repeat(32)).setRevision(2).setRecordSha256(hash).setSlotRevision(hash).setDesiredState("active")
        AndroidEnhancementGrantValidation.query(QueryMutationResponse.newBuilder().setReceipt(receipt).setCommittedProfileId(profile).setEnhancementGrant(result).build())
        assertThrows(AndroidControlV1ProviderDataException::class.java){AndroidEnhancementGrantValidation.query(QueryMutationResponse.newBuilder().setReceipt(receipt).setCommittedProfileId(profile).build())}
    }

    @Test fun `choices read retains a same lineage advanced source for its next request`() {
        for(source in listOf(version(),version().toBuilder().setGeneration(3).build())) {
            val command=ExecuteRequest.newBuilder().setReadEnhancementGrantChoices(ReadEnhancementGrantChoicesRequest.newBuilder()
                .setProfileId(profile).setExpectedStateVersion(version()).setExpectedConfigurationRevision(hash).setExpectedArtifactSha256(hash)
                .setExpectedOwnerEpoch("rm1:"+"a".repeat(32)+":1").setKind(EnhancementGrantChoiceKind.ENHANCEMENT_GRANT_CHOICE_KIND_RULE).setLimit(2)).build()
            val envelope=RequestEnvelope.newBuilder().setProtocolVersion(1).setSchemaFingerprint(SchemaMetadata.SCHEMA_FINGERPRINT)
                .setRequestId("choices-read-1").setDeadlineUnixMs(now+5000).setExecute(command).build()
            val page=ReadEnhancementGrantChoicesResponse.newBuilder().setProfileId(profile).setSourceStateVersion(source)
                .setConfigurationRevision(hash).setCatalogIdentitySha256(hash).setKind(EnhancementGrantChoiceKind.ENHANCEMENT_GRANT_CHOICE_KIND_RULE)
                .setTotalChoices(1).setNextOffset(1).addRules(EnhancementGrantRuleChoice.newBuilder()
                    .setRuleSpace("main").setRuleFingerprint(hash).setOriginalAdapter("Proxy")).build()
            val forwarded=mutableListOf<RequestEnvelope>()
            val core=AndroidCoreControlV1RuntimeOperations({}, {raw ->
                val request=RequestEnvelope.parseFrom(raw); forwarded.add(request)
                ResponseEnvelope.newBuilder().setProtocolVersion(1).setSchemaFingerprint(SchemaMetadata.SCHEMA_FINGERPRINT)
                    .setRequestId(request.requestId).setCompletedUnixMs(now)
                    .setExecute(ExecuteResponse.newBuilder().setReadEnhancementGrantChoices(page)).build().toByteArray()
            }, {fail("reading choices must not stage a mutation")})
            val result=core.execute(envelope).readEnhancementGrantChoices
            assertEquals(page,result)
            assertEquals(source,result.sourceStateVersion)
            val followup=envelope.toBuilder().setRequestId("choices-read-2").setExecute(command.toBuilder()
                .setReadEnhancementGrantChoices(command.readEnhancementGrantChoices.toBuilder().setExpectedStateVersion(result.sourceStateVersion))).build()
            assertEquals(page,core.execute(followup).readEnhancementGrantChoices)
            assertEquals(listOf(envelope,followup),forwarded)
            assertEquals(source,forwarded.last().execute.readEnhancementGrantChoices.expectedStateVersion)
        }
    }

    @Test fun `TARGET choices retain ambiguous actual references and exact visible list fence`() {
        val target=RuntimeTargetIdentity.newBuilder().setKind("domain").setValue("example.com").setPort(443).setProtocol("tcp").setFamily("any").build()
        val request=ExecuteRequest.newBuilder().setReadEnhancementGrantChoices(ReadEnhancementGrantChoicesRequest.newBuilder()
            .setProfileId(profile).setExpectedStateVersion(version()).setExpectedConfigurationRevision(hash).setExpectedArtifactSha256(hash)
            .setExpectedOwnerEpoch("rm1:"+"a".repeat(32)+":1").setKind(EnhancementGrantChoiceKind.ENHANCEMENT_GRANT_CHOICE_KIND_TARGET)
            .setTarget(target).setLimit(2).setExpectedChoicesRevision(hash)).build()
        AndroidEnhancementGrantValidation.request(request)
        val rule=EnhancementGrantRuleChoice.newBuilder().setRuleSpace("main").setRuleFingerprint(hash).setOriginalAdapter("Proxy")
        fun choice(id:String)=EnhancementGrantTargetChoice.newBuilder().setObservationRef(id).setTarget(target).setRule(rule)
            .setIssuedAtUnixMs(now).setValidUntilUnixMs(now+30000).build()
        val page=ReadEnhancementGrantChoicesResponse.newBuilder().setProfileId(profile).setSourceStateVersion(version())
            .setConfigurationRevision(hash).setCatalogIdentitySha256(hash).setKind(EnhancementGrantChoiceKind.ENHANCEMENT_GRANT_CHOICE_KIND_TARGET)
            .setTargetReviewSupported(true).setChoicesRevision(hash).setTotalChoices(2).setNextOffset(2)
            .addTargets(choice("actual-match-one")).addTargets(choice("actual-match-two")).build()
        fun checkPage(p:ReadEnhancementGrantChoicesResponse)=AndroidEnhancementGrantValidation.result(request,
            ExecuteResponse.newBuilder().setReadEnhancementGrantChoices(p).build())
        checkPage(page)
        for (bad in listOf(page.toBuilder().clearSourceStateVersion().build(),
            page.toBuilder().setSourceStateVersion(StateVersion.getDefaultInstance()).build(),
            page.toBuilder().setSourceStateVersion(version().toBuilder().clearLineage()).build(),
            page.toBuilder().setSourceStateVersion(version().toBuilder().setLineage("not-a-lineage")).build(),
            page.toBuilder().setSourceStateVersion(version().toBuilder().setGeneration(0)).build(),
            page.toBuilder().setSourceStateVersion(version().toBuilder().setGeneration(-1L)).build(),
            page.toBuilder().setSourceStateVersion(version().toBuilder().setGeneration(1)).build(),
            page.toBuilder().setSourceStateVersion(version().toBuilder().setLineage("s1:"+"b".repeat(32)).setGeneration(3)).build(),
            page.toBuilder().setProfileId("other-profile").build(),
            page.toBuilder().setConfigurationRevision("sha256:"+"b".repeat(64)).build(),
            page.toBuilder().setCatalogIdentitySha256("invalid").build(),
            page.toBuilder().setKind(EnhancementGrantChoiceKind.ENHANCEMENT_GRANT_CHOICE_KIND_GROUP).build(),
            page.toBuilder().setTotalChoices(1).build(),
            page.toBuilder().setNextOffset(-1).build(),
            page.toBuilder().addTargets(choice("beyond-request-limit")).setTotalChoices(3).setNextOffset(3).build(),
            page.toBuilder().setChoicesRevision("sha256:"+"b".repeat(64)).build(),
            page.toBuilder().setTargets(1,choice("actual-match-one")).build(),
            page.toBuilder().setTargets(1,page.getTargets(1).toBuilder().setTarget(target.toBuilder().setPort(8443))).build(),
            page.toBuilder().clearTargets().setNextOffset(0).build())) {
            assertThrows(AndroidControlV1ProviderDataException::class.java){checkPage(bad)}
        }
        assertThrows(AndroidControlV1ProviderDataException::class.java){AndroidEnhancementGrantValidation.request(request.toBuilder()
            .setReadEnhancementGrantChoices(request.readEnhancementGrantChoices.toBuilder().setOffset(1).clearExpectedChoicesRevision()).build())}
    }

    @Test fun `imported pending revoke survives binary storage reopen with local owner and original source`() {
        val record=storedRecord("original-profile")
        val original=revokeIntent(record)
        val destination=File(Files.createTempDirectory("restored-grant-intent-test").toFile(),"private/intent.pb")
        fun store()=AndroidTargetOperationIntentStore(destination,nowMs={now},syncDirectory={directory ->
            FileChannel.open(directory.toPath(),StandardOpenOption.READ).use {it.force(true)}
        })
        val create=TargetOperationIntentRequest.newBuilder().setCreate(CreateTargetOperationIntent.newBuilder()
            .setExpectedRevision(AndroidTargetOperationIntentStore.EMPTY_REVISION).setIntent(original)).build()
        val saved=store().execute(TargetOperationIntentRequest.parseFrom(create.toByteArray()))
        val restored=store().execute(TargetOperationIntentRequest.newBuilder().setRead(true).build())
        assertEquals(saved,TargetOperationIntentResponse.parseFrom(restored.toByteArray()))
        val pending=restored.snapshot.intent.enhancementGrantRevoke
        assertEquals(original,restored.snapshot.intent)
        assertEquals(profile,pending.command.profileId)
        assertEquals("original-profile",pending.reviewedRecord.source.profileId)
        assertEquals(record,pending.reviewedRecord)
        assertEquals(original.enhancementGrantRevoke.mutationRef,pending.mutationRef)
    }

    @Test fun `imported pending revoke rejects command owner slot collection and mutation ref changes`() {
        val original=revokeIntent(storedRecord("original-profile"))
        val pending=original.enhancementGrantRevoke
        val command=pending.command
        val otherHash="sha256:"+"b".repeat(64)
        for(changed in listOf(
            command.toBuilder().setProfileId("other-profile").build(),
            command.toBuilder().setProfileId(pending.reviewedRecord.source.profileId).build(),
            command.toBuilder().setRecordId("egr1:"+"c".repeat(32)).build(),
            command.toBuilder().setExpectedRecordRevision(command.expectedRecordRevision+1).build(),
            command.toBuilder().setExpectedRecordSha256(otherHash).build(),
            command.toBuilder().setExpectedSlotRevision(otherHash).build(),
            command.toBuilder().setExpectedCollectionRevision(otherHash).build(),
        )) {
            val changedIntent=original.toBuilder().setEnhancementGrantRevoke(pending.toBuilder().setCommand(changed)).build()
            assertThrows(IllegalArgumentException::class.java) {
                AndroidTargetOperationIntentValidation.intent(TargetOperationIntent.parseFrom(changedIntent.toByteArray()))
            }
        }
        for(changed in listOf(
            pending.mutationRef.toBuilder().setOperation(Operation.OPERATION_CONFIRM_ENHANCEMENT_GRANT).build(),
            pending.mutationRef.toBuilder().setPayloadFingerprint(otherHash).build(),
            pending.mutationRef.toBuilder().setCreatedUnixMs(now+1).build(),
            pending.mutationRef.toBuilder().setExpiresUnixMs(now+1).build(),
        )) {
            val changedIntent=original.toBuilder().setEnhancementGrantRevoke(pending.toBuilder().setMutationRef(changed)).build()
            assertThrows(IllegalArgumentException::class.java) {
                AndroidTargetOperationIntentValidation.intent(TargetOperationIntent.parseFrom(changedIntent.toByteArray()))
            }
        }
    }

    @Test fun `imported pending revoke rejects a different reviewed record or malformed provenance`() {
        val original=revokeIntent(storedRecord("original-profile"))
        val pending=original.enhancementGrantRevoke
        for(changed in listOf(
            pending.reviewedRecord.toBuilder().setRecordId("egr1:"+"c".repeat(32)).build(),
            pending.reviewedRecord.toBuilder().setRevision(pending.reviewedRecord.revision+1).build(),
            pending.reviewedRecord.toBuilder().setIdentitySha256("sha256:"+"b".repeat(64)).build(),
        )) {
            assertThrows(IllegalArgumentException::class.java) {
                AndroidTargetOperationIntentValidation.intent(original.toBuilder()
                    .setEnhancementGrantRevoke(pending.toBuilder().setReviewedRecord(changed)).build())
            }
        }
        assertThrows(AndroidControlV1ProviderDataException::class.java) {
            AndroidTargetOperationIntentValidation.intent(original.toBuilder().setEnhancementGrantRevoke(
                pending.toBuilder().setReviewedRecord(pending.reviewedRecord.toBuilder().clearSource())).build())
        }
    }

    @Test fun `typed grant confirm and revoke retain reviewed metadata with exact command and ref`() {
        val group=EnhancementGrantGroupBinding.newBuilder().setName("Proxy").setSemanticSha256(hash).setMemberSetSha256(hash)
        val permissions=EnhancementGrantPermissions.newBuilder().setWithinOriginalGroup(true).setDirectToProxy(false).setProxyToDirect(false).setActiveProbe(false).setHedge(false)
        val review=EnhancementGrantReview.newBuilder().setProfileId(profile).setReviewId(confirm().confirmEnhancementGrant.reviewId)
            .setReviewSha256(hash).setConfigurationRevision(hash).setCollectionRevision(hash).setSlotRevision(hash).setScopeSha256(hash)
            .setValidUntilUnixMs(now+30000).setScope(EnhancementGrantScope.newBuilder().setGroup(group)).setPermissions(permissions).build()
        val envelope=request(confirm())
        val intent=TargetOperationIntent.newBuilder().setIntentId("toi1_"+"a".repeat(32)).setCreatedUnixMs(now)
            .setEnhancementGrantConfirm(PendingEnhancementGrantConfirmIntent.newBuilder().setCommand(envelope.execute.confirmEnhancementGrant)
                .setMutationRef(envelope.mutationRef).setReviewed(review)).build()
        AndroidTargetOperationIntentValidation.intent(intent)
        for(changed in listOf(
            review.toBuilder().setProfileId("other-profile").build(),
            review.toBuilder().setReviewId("egrp1:"+"c".repeat(32)).build(),
            review.toBuilder().setReviewSha256("sha256:"+"b".repeat(64)).build(),
            review.toBuilder().setSlotRevision("sha256:"+"b".repeat(64)).build(),
            review.toBuilder().setCollectionRevision("sha256:"+"b".repeat(64)).build(),
        )) {
            assertThrows(IllegalArgumentException::class.java){AndroidTargetOperationIntentValidation.intent(intent.toBuilder().setEnhancementGrantConfirm(
                intent.enhancementGrantConfirm.toBuilder().setReviewed(changed)).build())}
        }
        val record=EnhancementGrantRecord.newBuilder().setSchemaVersion(1).setRecordId("egr1:"+"b".repeat(32)).setRevision(2).setIdentitySha256(hash)
            .setSource(EnhancementGrantSource.newBuilder().setProfileId(profile).setContentSha256(hash).setConfigurationRevision(hash))
            .setScope(review.scope).setPermissions(review.permissions).setOrigin("explicit_review_confirm").setReviewSha256(hash).setCreatedAtUnixMs(now).build()
        val revoke=ExecuteRequest.newBuilder().setRevokeEnhancementGrant(RevokeEnhancementGrantRequest.newBuilder().setProfileId(profile).setRecordId(record.recordId)
            .setExpectedRecordRevision(record.revision).setExpectedRecordSha256(hash).setExpectedSlotRevision(hash).setExpectedCollectionRevision(hash)).build()
        val revokeRequest=request(revoke)
        val revoked=intent.toBuilder().clearEnhancementGrantConfirm().setEnhancementGrantRevoke(PendingEnhancementGrantRevokeIntent.newBuilder()
            .setCommand(revoke.revokeEnhancementGrant).setMutationRef(revokeRequest.mutationRef).setReviewedRecord(record)).build()
        AndroidTargetOperationIntentValidation.intent(revoked)
        assertThrows(IllegalArgumentException::class.java){AndroidTargetOperationIntentValidation.intent(revoked.toBuilder().setEnhancementGrantRevoke(
            revoked.enhancementGrantRevoke.toBuilder().setReviewedRecord(record.toBuilder().setRevision(3))).build())}
    }
}
