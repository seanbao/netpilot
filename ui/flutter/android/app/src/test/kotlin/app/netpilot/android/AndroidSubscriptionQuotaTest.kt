package app.netpilot.android

import app.netpilot.contract.v1.*
import org.junit.Assert.*
import org.junit.Test

class AndroidSubscriptionQuotaTest {
    private val quota = AndroidSubscriptionQuota.parse("download=22; upload=12; total=100; expire=1800000000", 123)!!
    private val lease = ProfileContentLease.newBuilder().setOpaqueToken("one").setExpiresUnixMs(Long.MAX_VALUE).build()
    private val source = "source-one"
    private val hash = "url-hash"
    private val session = AndroidSubscriptionQuotaSession()

    @Test fun `remaining bytes are clamped without overflowing and expiry is independent`() {
        assertEquals(66L, quota.remaining)
        assertEquals(123L, quota.capturedMs)
        val expiry = AndroidSubscriptionQuota.parse("expire=1800000000", 5)!!
        assertNull(expiry.remaining)
        assertEquals(1800000000L, expiry.expire)
        assertEquals(0L, AndroidSubscriptionQuota.parse("total=1; upload=${Long.MAX_VALUE}; download=${Long.MAX_VALUE}", 6)?.remaining)
        for (bad in listOf("total=-1", "download=foo", "upload=1.5", "total=+8", "upload=9223372036854775808", "expire", "expire=1; expire=3")) {
            assertNull(AndroidSubscriptionQuota.parse("expire=2; $bad", 10))
        }
        assertNull(AndroidSubscriptionQuota.parse("total=0;upload=1;download=2", 10))
    }

    private fun stage() = session.stage(FetchProfileSubscriptionResponse.newBuilder().setLease(lease).setSourceUrlSha256(hash).build(), quota)

    private fun preview(unchanged: Boolean, token: ProfileContentLease = lease) {
        val command = ProfileUpdateCommand.newBuilder().setProfileId("p").setExpectedSubscriptionSourceId(source).setSubscriptionUrlSha256(hash)
        val request = RequestEnvelope.newBuilder().setProfileContentLease(token).setExecute(
            ExecuteRequest.newBuilder().setPreviewProfileUpdate(PreviewProfileUpdateRequest.newBuilder().setCommand(command)))
        val result = PreviewProfileUpdateResponse.newBuilder()
        if (unchanged) result.addWarnings("subscription_content_unchanged")
        session.observe(request.build(), ExecuteResponse.newBuilder().setPreviewProfileUpdate(result).build())
    }

    @Test fun `unchanged manual checks bind only the downloaded lease and exact source and can be invalidated`() {
        stage()
        preview(true, lease.toBuilder().setOpaqueToken("another").build())
        assertNull(session.read("p", source))
        preview(true)
        assertEquals(quota, session.read("p", source))
        assertNull(session.read("another", source))
        assertNull(session.read("p", "readded"))
        stage()
        preview(false)
        assertNull(session.read("p", source))
        preview(true)
        session.observe(RequestEnvelope.getDefaultInstance(), ExecuteResponse.newBuilder().setUpdateProfileSubscription(
            RuntimeMutationResponse.newBuilder().setProfileId("p")).build())
        assertNull(session.read("p", source))
        preview(true)
        assertNull(session.read("p", source))
        stage()
        preview(true)
        session.observe(RequestEnvelope.getDefaultInstance(), ExecuteResponse.newBuilder().setDeleteProfile(
            DeleteProfileResponse.newBuilder().setProfileId("p")).build())
        assertNull(session.read("p", source))
    }

    @Test fun `confirmed changes bind the reviewed source and cancelled changes cannot publish later`() {
        val command = ProfileUpdateCommand.newBuilder()
            .setProfileId("p").setSubscriptionUrlSha256(hash).setExpectedSubscriptionSourceId(source)
        val apply = RequestEnvelope.newBuilder().setProfileContentLease(lease)
            .setExecute(ExecuteRequest.newBuilder().setApplyProfileUpdate(
                ApplyProfileUpdateRequest.newBuilder().setCommand(command))).build()
        val applied = ExecuteResponse.newBuilder().setApplyProfileUpdate(
            RuntimeMutationResponse.newBuilder().setProfileId("p")).build()

        stage()
        preview(false)
        session.observe(apply, applied)
        assertEquals(quota, session.read("p", source))
        session.clear("p", "other-source")
        assertEquals(quota, session.read("p", source))
        stage()
        preview(false)
        session.clear("p", source)
        session.observe(apply, applied)
        assertNull(session.read("p", source))
    }

    @Test fun `new imports bind on saved lifecycle read and releasing a cancelled lease cannot publish it`() {
        fun apply() {
            val cmd = ProfileUpdateCommand.newBuilder().setNewSubscriptionUrl("https://example.org").setSubscriptionUrlSha256(hash)
            session.observe(RequestEnvelope.newBuilder().setProfileContentLease(lease).setExecute(ExecuteRequest.newBuilder()
                .setApplyProfileUpdate(ApplyProfileUpdateRequest.newBuilder().setCommand(cmd))).build(),
                ExecuteResponse.newBuilder().setApplyProfileUpdate(RuntimeMutationResponse.newBuilder().setProfileId("p")).build())
        }
        fun lifecycle() {
            session.observe(RequestEnvelope.newBuilder().setExecute(ExecuteRequest.newBuilder().setGetProfileLifecycle(
                GetProfileLifecycleRequest.newBuilder().setProfileId("p"))).build(), ExecuteResponse.newBuilder().setGetProfileLifecycle(
                GetProfileLifecycleResponse.newBuilder().setProfileId("p").setSubscription(ProfileSubscriptionMetadata.newBuilder()
                    .setSourceId(source).setUrlSha256(hash))).build())
        }
        stage()
        session.observe(RequestEnvelope.newBuilder().setExecute(ExecuteRequest.newBuilder().setPutProfileContent(PutProfileContentRequest.newBuilder()
            .setRelease(ReleasePutProfileContentRequest.newBuilder().setLease(lease)))).build(), ExecuteResponse.newBuilder()
            .setPutProfileContent(PutProfileContentResponse.getDefaultInstance()).build())
        apply()
        lifecycle()
        assertNull(session.read("p", source))
        stage()
        apply()
        assertNull(session.read("p", source))
        lifecycle()
        assertEquals(quota, session.read("p", source))
        assertNull(AndroidSubscriptionQuotaSession().read("p", source))
    }
}
