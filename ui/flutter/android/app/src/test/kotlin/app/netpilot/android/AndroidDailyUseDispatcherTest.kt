package app.netpilot.android

import app.netpilot.contract.v1.*
import org.junit.Assert.*
import org.junit.Test

class AndroidDailyUseDispatcherTest {
    private val operations = listOf(
        Operation.OPERATION_LIST_INSTALLED_APPS, Operation.OPERATION_READ_RULE_DRAFT,
        Operation.OPERATION_WRITE_RULE_DRAFT, Operation.OPERATION_DELETE_RULE_DRAFT,
        Operation.OPERATION_FETCH_PROFILE_SUBSCRIPTION,
    )
    private fun dispatcher(provider: AndroidControlV1DailyUseOperations?) = AndroidControlV1Dispatcher(
        providers = AndroidControlV1ReadProviders(
            uiPreferences = AndroidUiPreferencesProvider { error("unexpected preference read") },
            notificationPermission = AndroidNotificationPermissionStatusProvider { error("unexpected permission read") },
            tunnelStatus = AndroidTunnelStatusProvider { error("unexpected tunnel read") },
            dailyUseOperations = provider,
        ),
        hostInfo = AndroidControlV1HostInfo("test-android", "test-core", 11),
        nowMs = { 1_800_000_000_000L },
    )
    private fun envelope(id: String) = RequestEnvelope.newBuilder()
        .setProtocolVersion(1).setSchemaFingerprint(SchemaMetadata.SCHEMA_FINGERPRINT)
        .setRequestId(id).setDeadlineUnixMs(1_800_000_005_000L)
    private fun exchange(dispatcher: AndroidControlV1Dispatcher, request: RequestEnvelope.Builder) =
        ResponseEnvelope.parseFrom(dispatcher.exchange(request.build().toByteArray()))
    private fun negotiate(dispatcher: AndroidControlV1Dispatcher) = exchange(dispatcher,
        envelope("negotiate-daily-use").setNegotiate(NegotiateRequest.newBuilder()
            .addSupportedProtocolVersions(1).setSchemaFingerprint(SchemaMetadata.SCHEMA_FINGERPRINT)
            .setClientName("netpilot-flutter").setClientVersion("test").setPlatform(Platform.PLATFORM_ANDROID)
            .addAllRequestedOperations(operations)))

    @Test fun `daily capabilities require installed process provider and have no business mutation ref`() {
        for (enabled in listOf(false, true)) {
            val dispatcher = dispatcher(if (enabled) AndroidControlV1DailyUseOperations { error("negotiation must not invoke provider") } else null)
            val response = negotiate(dispatcher)
            assertEquals(ResponseEnvelope.ResponseCase.NEGOTIATE, response.responseCase)
            val capabilities = response.negotiate.operationsList.filter { it.operation in operations }
            assertEquals(5, capabilities.size)
            capabilities.forEach { capability ->
                assertEquals(enabled, capability.enabled)
                assertEquals(OperationOwner.OPERATION_OWNER_PLATFORM_HOST, capability.owner)
                assertFalse(capability.mutationRefRequired)
            }
        }
    }

    @Test fun `host draft commands route once without invoking Core and disabled host fails closed`() {
        val requests = listOf(
            ExecuteRequest.newBuilder().setListInstalledApps(ListInstalledAppsRequest.getDefaultInstance()).build(),
            ExecuteRequest.newBuilder().setReadRuleDraft(ReadRuleDraftRequest.newBuilder().setProfileId("profile-a")).build(),
            ExecuteRequest.newBuilder().setWriteRuleDraft(WriteRuleDraftRequest.getDefaultInstance()).build(),
            ExecuteRequest.newBuilder().setDeleteRuleDraft(DeleteRuleDraftRequest.getDefaultInstance()).build(),
            ExecuteRequest.newBuilder().setFetchProfileSubscription(FetchProfileSubscriptionRequest.getDefaultInstance()).build(),
        )
        val responses = listOf(
            ExecuteResponse.newBuilder().setListInstalledApps(ListInstalledAppsResponse.getDefaultInstance()).build(),
            ExecuteResponse.newBuilder().setReadRuleDraft(ReadRuleDraftResponse.getDefaultInstance()).build(),
            ExecuteResponse.newBuilder().setWriteRuleDraft(WriteRuleDraftResponse.getDefaultInstance()).build(),
            ExecuteResponse.newBuilder().setDeleteRuleDraft(DeleteRuleDraftResponse.getDefaultInstance()).build(),
            ExecuteResponse.newBuilder().setFetchProfileSubscription(FetchProfileSubscriptionResponse.getDefaultInstance()).build(),
        )
        var calls = 0
        val active = dispatcher(AndroidControlV1DailyUseOperations { request ->
            val index = requests.indexOf(request)
            check(index >= 0)
            calls++
            responses[index]
        })
        val disabled = dispatcher(null)
        negotiate(active)
        negotiate(disabled)
        requests.forEachIndexed { index, request ->
            val response = exchange(active, envelope("daily-active-$index").setExecute(request))
            assertEquals(responses[index], response.execute)
            val unavailable = exchange(disabled, envelope("daily-disabled-$index").setExecute(request))
            assertEquals(ErrorCode.ERROR_CODE_UNSUPPORTED_OPERATION, unavailable.error.code)
        }
        assertEquals(5, calls)
    }

    @Test fun `working-data result cannot be rebound to another operation`() {
        val dispatcher = dispatcher(AndroidControlV1DailyUseOperations {
            ExecuteResponse.newBuilder().setDeleteRuleDraft(DeleteRuleDraftResponse.getDefaultInstance()).build()
        })
        negotiate(dispatcher)
        val response = exchange(dispatcher, envelope("daily-rebound").setExecute(
            ExecuteRequest.newBuilder().setReadRuleDraft(ReadRuleDraftRequest.newBuilder().setProfileId("profile-a")),
        ))
        assertEquals(ResponseEnvelope.ResponseCase.ERROR, response.responseCase)
        assertEquals(ErrorCode.ERROR_CODE_INTERNAL, response.error.code)
    }

    @Test fun `subscription fixed support metadata stays outside user message and excludes sensitive details`() {
        val safeFailure = AndroidSubscriptionDownloadException.from(
            AndroidSubscriptionDownloadPhase.HTTP_TRANSPORT,
            javax.net.ssl.SSLHandshakeException("https://secret.example/feed?token=do-not-retain"),
        )
        val dispatcher = dispatcher(AndroidControlV1DailyUseOperations { throw safeFailure })
        negotiate(dispatcher)
        val response = exchange(dispatcher, envelope("daily-safe-subscription-failure").setExecute(
            ExecuteRequest.newBuilder().setFetchProfileSubscription(FetchProfileSubscriptionRequest.getDefaultInstance()),
        ))
        assertEquals(ErrorCode.ERROR_CODE_UNAVAILABLE, response.error.code)
        assertEquals(ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST, response.error.origin)
        assertTrue(response.error.retryable)
        assertEquals("subscription could not be downloaded; current configuration was kept", response.error.message)
        assertEquals(0, response.error.fieldViolationsCount)
        assertFalse(response.error.message.contains("HTTP_TRANSPORT"))
        assertFalse(response.error.message.contains("TLS_HANDSHAKE"))
        assertEquals(mapOf(
            "channel" to AndroidControlV1Registrar.CHANNEL,
            "subscription_failure_phase" to "HTTP_TRANSPORT",
            "subscription_failure_types" to "TLS_HANDSHAKE",
        ), response.error.metadataMap)
        assertFalse(response.toString().contains("SSLHandshakeException"))
        assertFalse(response.toString().contains("secret.example"))
        assertFalse(response.toString().contains("do-not-retain"))
    }
}
