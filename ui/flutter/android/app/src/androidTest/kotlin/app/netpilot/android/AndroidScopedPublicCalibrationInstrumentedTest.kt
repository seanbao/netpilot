package app.netpilot.android

import android.content.Context
import android.net.ConnectivityManager
import android.net.NetworkCapabilities
import android.net.VpnService
import android.util.AtomicFile
import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
import java.io.File
import java.security.MessageDigest
import org.json.JSONArray
import org.json.JSONObject
import org.junit.Test
import org.junit.Assume.assumeTrue
import org.junit.runner.RunWith

/** Fixed, opt-in calibration only; it never starts VPN or mutates a Profile/grant. */
@RunWith(AndroidJUnit4::class)
class AndroidScopedPublicCalibrationInstrumentedTest {
    @Test fun fixedPublicResponseWithoutVpnUsesPlatformTrustAndCompleteBody() {
        val args = InstrumentationRegistry.getArguments()
        assumeTrue("dedicated fixed public calibration only", args.getString("netpilotScopedPublicCalibration") == "true")
        val run = args.getString("netpilotScopedPublicCalibrationRunId").orEmpty()
        require(run.matches(Regex("[0-9a-f]{16}")))
        val hostname = args.getString("netpilotScopedPublicCalibrationHost") ?: "www.baidu.com"
        require(hostname in setOf("www.baidu.com", "www.bing.com", "cn.bing.com"))
        val context = InstrumentationRegistry.getInstrumentation().targetContext
        check(VpnService.prepare(context) == null) { "do not alter VPN authority for calibration" }
        NetpilotRuntime.setup(context)
        val host = ProductionControlV1ConnectedTestClient(context)
        check(host.tunnelStatus().lifecycle.state == app.netpilot.contract.v1.TunnelLifecycleState.TUNNEL_LIFECYCLE_STATE_STOPPED) {
            "calibration must not stop or take over a running user VPN"
        }
        val manager = context.getSystemService(Context.CONNECTIVITY_SERVICE) as ConnectivityManager
        val caps = checkNotNull(manager.getNetworkCapabilities(checkNotNull(manager.activeNetwork)))
        check(caps.hasCapability(NetworkCapabilities.NET_CAPABILITY_INTERNET) &&
            caps.hasCapability(NetworkCapabilities.NET_CAPABILITY_VALIDATED) &&
            !caps.hasTransport(NetworkCapabilities.TRANSPORT_VPN)) { "calibration needs a verified non-VPN network" }
        val reportFile = File(context.noBackupFilesDir, "scoped-public-calibration/$run/report.json")
        check(!reportFile.exists() && !File(reportFile.path + ".bak").exists() &&
            !File(reportFile.path + ".new").exists()) { "use a new run; never overwrite a prior calibration" }
        val probe = AndroidScopedPublicResponseProbe(hostname = hostname)
        val row = probe.request("fixed_public_calibration")
        val worker = probe.workerStatus()
        val report = scopedPublicResponseJSON(row).put("purpose", "fixed_public_client_calibration_not_product_learning")
            .put("run_id", run).put("client_requests", 1).put("profile_mutations", 0).put("grant_mutations", 0)
            .put("native_learning_proof", false).put("actual_egress_known", false)
            .put("network_metered", !caps.hasCapability(NetworkCapabilities.NET_CAPABILITY_NOT_METERED))
            .put("worker_status_terminated", worker.terminated ?: JSONObject.NULL).put("worker_status_busy", worker.busy)
            .put("installed_main_apk_sha256", scopedCalibrationFileSHA(File(context.applicationInfo.sourceDir)))
        check(reportFile.parentFile!!.mkdirs() || reportFile.parentFile!!.isDirectory)
        val bytes = report.toString().toByteArray(Charsets.UTF_8)
        check(bytes.size <= 64 * 1024)
        val atomic = AtomicFile(reportFile)
        val stream = atomic.startWrite()
        try { stream.write(bytes); atomic.finishWrite(stream) }
        catch (failure: Throwable) { atomic.failWrite(stream); throw failure }
        InstrumentationRegistry.getInstrumentation().sendStatus(2, android.os.Bundle().apply {
            putString("netpilot_scoped_public_calibration_report", "scoped-public-calibration/$run/report.json")
            putBoolean("netpilot_scoped_public_calibration_complete", row.success)
            putString("netpilot_scoped_public_calibration_failure", row.failureCode ?: "none")
        })
        check(row.success && row.tlsIdentityVerified && row.completeResponse && row.responseEOF &&
            row.contentLength == row.observedBodyBytes && row.observedBodyBytes > 0 &&
            row.observedBodySHA256?.matches(Regex("[0-9a-f]{64}")) == true) {
            "fixed public calibration did not meet TLS/full-body/EOF contract"
        }
        check(row.workerTerminated == true && !row.workerBusy && worker.terminated == true && !worker.busy &&
            row.plainSocketClosed == true && row.tlsSocketClosed == true && row.socketCloseFailureTypes.isEmpty()) {
            "calibration cleanup is not proven complete"
        }
    }
}

/** Complete typed client facts only; no raw headers/body, credentials or exception messages. */
internal fun scopedPublicResponseJSON(v: AndroidScopedPublicResponseProbe.Report): JSONObject = JSONObject()
    .put("request_id", v.requestID).put("label", v.label).put("connect_authority", v.connectAuthority)
    .put("literal_ip_control", v.literalIPControl).put("started_unix_ms", v.startedUnixMS)
    .put("ended_unix_ms", v.endedUnixMS ?: JSONObject.NULL).put("elapsed_ms", v.elapsedMS)
    .put("absolute_budget_ms", v.absoluteBudgetMS).put("hostname", v.hostname).put("port", v.port)
    .put("path", v.path).put("protocol", v.protocol).put("stage", v.stage.name)
    .put("application_local_port", v.applicationLocalPort ?: JSONObject.NULL)
    .put("application_local_ip", v.applicationLocalIP ?: JSONObject.NULL)
    .put("resolved_connect_ip", v.resolvedConnectIP ?: JSONObject.NULL)
    .put("client_socket_peer_ip", v.clientSocketPeerIP ?: JSONObject.NULL)
    .put("socket_connect_returned_unix_ms", v.socketConnectReturnedUnixMS ?: JSONObject.NULL)
    .put("socket_connect_returned_elapsed_ms", v.socketConnectReturnedElapsedMS ?: JSONObject.NULL)
    .put("tls_identity_verified", v.tlsIdentityVerified).put("tls_verified_unix_ms", v.tlsVerifiedUnixMS ?: JSONObject.NULL)
    .put("tls_leaf_sha256", v.tlsLeafSHA256 ?: JSONObject.NULL).put("tls_trust", v.tlsTrust)
    .put("http_request_write_started", v.httpRequestWriteStarted).put("http_request_sent", v.httpRequestSent)
    .put("http_status", v.httpStatus ?: JSONObject.NULL).put("header_bytes", v.headerBytes)
    .put("content_length", v.contentLength ?: JSONObject.NULL).put("observed_body_bytes", v.observedBodyBytes)
    .put("observed_body_sha256", v.observedBodySHA256 ?: JSONObject.NULL)
    .put("first_body_byte_elapsed_ms", v.firstBodyByteElapsedMS ?: JSONObject.NULL)
    .put("last_body_progress_elapsed_ms", v.lastBodyProgressElapsedMS ?: JSONObject.NULL)
    .put("extra_body_byte_observed", v.extraBodyByteObserved).put("response_eof", v.responseEOF)
    .put("complete_response", v.completeResponse).put("expected_body_sha256", v.expectedBodySHA256 ?: JSONObject.NULL)
    .put("expected_body_matches", v.expectedBodyMatches ?: JSONObject.NULL).put("success", v.success)
    .put("failure_stage", v.failureStage?.name ?: JSONObject.NULL).put("failure_code", v.failureCode ?: JSONObject.NULL)
    .put("failure_types", JSONArray(v.failureTypes)).put("worker_request_id", v.workerRequestID ?: JSONObject.NULL)
    .put("worker_started", v.workerStarted).put("worker_terminated", v.workerTerminated ?: JSONObject.NULL)
    .put("worker_busy", v.workerBusy).put("plain_socket_closed", v.plainSocketClosed ?: JSONObject.NULL)
    .put("tls_socket_closed", v.tlsSocketClosed ?: JSONObject.NULL).put("socket_close_failure_types", JSONArray(v.socketCloseFailureTypes))
    .apply {
        if (v.controlledFixtureSHA256 != null) {
            put("controlled_fixture_sha256", v.controlledFixtureSHA256)
            put("controlled_manifest_sha256", v.controlledManifestSHA256)
            put("controlled_response_body_base64", v.controlledResponseBodyBase64 ?: JSONObject.NULL)
            put("controlled_receipt_verified", v.controlledReceiptVerified ?: JSONObject.NULL)
            put("controlled_expected_egress", v.controlledExpectedEgress)
            put("body_validation_kind", "exact_request_targetlab_receipt")
        }
    }

private fun scopedCalibrationFileSHA(file: File): String = file.inputStream().buffered().use { input ->
    val hash = MessageDigest.getInstance("SHA-256")
    val buffer = ByteArray(64 * 1024)
    while (true) { val size = input.read(buffer); if (size < 0) break; hash.update(buffer, 0, size) }
    hash.digest().joinToString("") { "%02x".format(it.toInt() and 255) }
}
