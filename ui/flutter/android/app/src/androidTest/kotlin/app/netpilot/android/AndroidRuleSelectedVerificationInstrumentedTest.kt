package app.netpilot.android

import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
import app.netpilot.contract.v1.*
import java.util.UUID
import org.junit.Assert.*
import org.junit.Test
import org.junit.runner.RunWith

/** Checks the installed JNI/Host contract without admitting a DNS or dial job. */
@RunWith(AndroidJUnit4::class)
class AndroidRuleSelectedVerificationInstrumentedTest {
    @Test fun installedNativeUnderstandsRuleSelectionAndRejectsExpiredConsent() {
        NetpilotRuntime.setup(InstrumentationRegistry.getInstrumentation().targetContext)
        val begin = ruleSelectionMetadataBegin(1, UUID.randomUUID().toString().replace("-", ""))
            .toBuilder().setUseRulePaths(true).build()
        val request = VerifyRuntimeTargetRequest.newBuilder().setBegin(begin).build()
        val response = AndroidTargetVerificationBroker(AndroidNativeTargetVerification).execute(request)
        assertEquals("rejected", response.disposition)
        assertEquals("deadline_elapsed", response.reasonCode)
        assertEquals(begin.ticket, response.ticket)
        assertEquals(0, response.resultsCount)
        assertEquals(0, response.dnsExchanges)
        assertFalse(response.nativeCallsPending)
    }
}

internal fun ruleSelectionMetadataBegin(now: Long, nonce: String): RuntimeTargetVerificationBegin {
    val hash = "sha256:" + "a".repeat(64)
    val source = RuntimeDNSCaptureSource.newBuilder().setCaptureId(nonce)
        .setOwnerEpoch("rm1:${nonce}:1").setArtifactSha256(hash)
        .setAndroidNetworkGeneration(1).setNetworkGeneration(1).setDnsEpoch(1)
        .setNetworkContextId("dns-network-v1:1:1").setDnsContextId("dns-network-v1:1:1:dns:1")
    return RuntimeTargetVerificationBegin.newBuilder().setProfileId("isolated-metadata-only")
        .setTicket(RuntimeTargetVerificationTicket.newBuilder().setVerificationId("tv1:$nonce")
            .setSource(source).setRouteSnapshotSha256(hash).setRouteSnapshotGeneration(1))
        .setTarget(RuntimeTargetIdentity.newBuilder().setKind("domain").setValue("example.test")
            .setPort(443).setProtocol("tcp").setFamily("any"))
        .setTimeoutMs(1000).setDeadlineUnixMs(now + 1000).build()
}
