package app.netpilot.android

import android.content.Context
import app.netpilot.contract.v1.ExecuteRequest
import app.netpilot.contract.v1.ExecuteResponse
import app.netpilot.contract.v1.ErrorCode
import app.netpilot.contract.v1.ErrorOrigin
import app.netpilot.contract.v1.Operation
import io.nekohasekai.netpilot.Netpilot
import java.io.File

/** Host working documents and physical-network I/O, separate from Core configuration authority. */
internal fun interface AndroidControlV1DailyUseOperations {
    fun execute(request: ExecuteRequest): ExecuteResponse
}

internal class AndroidTypedControlV1DailyUseOperations(
    private val apps: Lazy<AndroidInstalledAppsProvider>,
    private val drafts: AndroidRuleDraftStore,
    private val subscriptions: AndroidProfileSubscriptionFetcher,
    private val subscriptionChecks: AndroidProfileSubscriptionChecks,
) : AndroidControlV1DailyUseOperations {
    override fun execute(request: ExecuteRequest): ExecuteResponse = try {
        ExecuteResponse.newBuilder().apply {
        when (request.operationCase) {
            ExecuteRequest.OperationCase.LIST_INSTALLED_APPS -> listInstalledApps = apps.value.listInstalledApps()
            ExecuteRequest.OperationCase.READ_RULE_DRAFT -> readRuleDraft = drafts.read(request.readRuleDraft)
            ExecuteRequest.OperationCase.WRITE_RULE_DRAFT -> writeRuleDraft = drafts.write(request.writeRuleDraft)
            ExecuteRequest.OperationCase.DELETE_RULE_DRAFT -> deleteRuleDraft = drafts.delete(request.deleteRuleDraft)
            ExecuteRequest.OperationCase.FETCH_PROFILE_SUBSCRIPTION -> fetchProfileSubscription = subscriptions.fetch(request.fetchProfileSubscription, AndroidSubscriptionQuotaSession.process)
            ExecuteRequest.OperationCase.PROFILE_SUBSCRIPTION_CHECK_SETTINGS ->
                profileSubscriptionCheckSettings = subscriptionChecks.settings(request.profileSubscriptionCheckSettings)
            else -> error("unsupported daily-use Host operation")
        }
        }.build()
    } catch (error: AndroidControlV1OperationException) {
        throw error
    } catch (_: IllegalArgumentException) {
        throw AndroidControlV1OperationException(
            ErrorCode.ERROR_CODE_INVALID_ARGUMENT, ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
            "daily-use input is invalid; existing configuration and input were kept",
        )
    } catch (_: Exception) {
        // DNS/TLS/storage exception messages can contain a URL or user input.
        // Return a safe action without attaching the original exception.
        val download = request.operationCase == ExecuteRequest.OperationCase.FETCH_PROFILE_SUBSCRIPTION
        throw AndroidControlV1OperationException(
            if (download) ErrorCode.ERROR_CODE_UNAVAILABLE else ErrorCode.ERROR_CODE_FAILED_PRECONDITION,
            ErrorOrigin.ERROR_ORIGIN_PLATFORM_HOST,
            if (download) "subscription could not be downloaded; current configuration was kept"
            else "working data could not be updated; reload before retrying; previous input was kept",
            retryable = download,
        )
    }
}

internal fun ExecuteRequest.OperationCase.dailyUseOperation(): Operation? = when (this) {
    ExecuteRequest.OperationCase.LIST_INSTALLED_APPS -> Operation.OPERATION_LIST_INSTALLED_APPS
    ExecuteRequest.OperationCase.READ_RULE_DRAFT -> Operation.OPERATION_READ_RULE_DRAFT
    ExecuteRequest.OperationCase.WRITE_RULE_DRAFT -> Operation.OPERATION_WRITE_RULE_DRAFT
    ExecuteRequest.OperationCase.DELETE_RULE_DRAFT -> Operation.OPERATION_DELETE_RULE_DRAFT
    ExecuteRequest.OperationCase.FETCH_PROFILE_SUBSCRIPTION -> Operation.OPERATION_FETCH_PROFILE_SUBSCRIPTION
    ExecuteRequest.OperationCase.PROFILE_SUBSCRIPTION_CHECK_SETTINGS -> Operation.OPERATION_PROFILE_SUBSCRIPTION_CHECK_SETTINGS
    else -> null
}

/** Activity recreation shares the same draft CAS lock and bounded download worker. */
internal object AndroidDailyUseProcessRuntime {
    private data class Runtime(
        val operations: AndroidControlV1DailyUseOperations,
        val checks: AndroidProfileSubscriptionChecks,
    )

    private var current: Runtime? = null

    fun acquire(context: Context): AndroidControlV1DailyUseOperations = runtime(context).operations

    fun subscriptionChecks(context: Context): AndroidProfileSubscriptionChecks = runtime(context).checks

    @Synchronized
    private fun runtime(context: Context): Runtime {
        current?.let { return it }
        val application = context.applicationContext
        val core = AndroidHostInternalCoreClient(
            ensureCoreInitialized = { AndroidNetpilotCoreRuntime.ensureInitialized(application) },
            executeCoreControlV1 = Netpilot::executeCoreControlV1,
        )
        val uploader = AndroidCoreProfileContentUploader(core)
        val fetcher = AndroidProfileSubscriptionFetcher.production(application, uploader)
        val notifications = AndroidSubscriptionUpdateNotifications(application)
        val checks = AndroidProfileSubscriptionChecks(
            store = AndroidFileSubscriptionCheckStore(application),
            backend = AndroidCoreSubscriptionCheckBackend(core, fetcher, uploader),
            schedule = { ensureAndroidSubscriptionCheckSchedule(application) },
            notifyUpdate = notifications::show,
            cancelNotification = notifications::cancel,
        )
        val operations = AndroidTypedControlV1DailyUseOperations(
            apps = lazy { AndroidInstalledAppsProvider.production(application) },
            drafts = AndroidRuleDraftStore(File(application.noBackupFilesDir, "netpilot-rule-drafts/documents.pb")),
            subscriptions = fetcher,
            subscriptionChecks = checks,
        )
        return Runtime(operations, checks).also { current = it }
    }
}
