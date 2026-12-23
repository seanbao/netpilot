package app.netpilot.android

import android.app.Activity
import android.content.Intent
import android.content.res.Configuration
import android.os.Build
import android.os.Bundle
import android.view.MotionEvent
import androidx.annotation.ChecksSdkIntAtLeast
import androidx.core.view.WindowCompat
import io.flutter.embedding.android.FlutterActivity
import io.flutter.embedding.engine.FlutterEngine
import java.util.concurrent.CountDownLatch
import java.util.concurrent.TimeUnit

private const val LAUNCH_HANDOFF_KEY = "netpilot.launchHandoffInbox"

private class RetainedHandoffs(val inbox: AndroidLaunchHandoffInbox, val qr: AndroidQrScanHandoff)

@ChecksSdkIntAtLeast(api = Build.VERSION_CODES.Q, lambda = 1)
internal inline fun configureAndroidLightBars(
    sdk: Int, disableNavigationContrast: () -> Unit, setStatusLight: () -> Unit, setNavigationLight: () -> Unit,
) {
    if (sdk >= Build.VERSION_CODES.Q) disableNavigationContrast()
    setStatusLight()
    // Earlier resource variants use a dark navigation background.
    if (sdk >= Build.VERSION_CODES.O_MR1) setNavigationLight()
}

class MainActivity : FlutterActivity() {
    private val composition by lazy { AndroidMainActivityComposition.create(this) }
    private lateinit var launchHandoffs: AndroidLaunchHandoffChannel
    private val firstFlutterUi = CountDownLatch(1)
    private var vpnPermissionGeneration: Long? = null
    private var activityRequestLifecycle: AndroidActivityRequestLifecycleAdapter? = null
    private lateinit var qrHandoff: AndroidQrScanHandoff
    private var qrScanner: AndroidQrScanChannel? = null
    private var subscriptionPrivacy: AndroidSubscriptionPrivacyChannel? = null

    override fun onCreate(savedInstanceState: Bundle?) {
        val retained = lastNonConfigurationInstance as? RetainedHandoffs
        qrHandoff = retained?.qr ?: AndroidQrScanHandoff(savedInstanceState?.getString(AndroidQrScanHandoff.REQUEST))
        val inbox = retained?.inbox
            ?: AndroidLaunchHandoffInbox.restore(savedInstanceState?.getString(LAUNCH_HANDOFF_KEY))
            ?: AndroidLaunchHandoffInbox()
        launchHandoffs = AndroidLaunchHandoffChannel(inbox)
        val launchIntent = intent?.takeIf(launchHandoffs::handles)
        if (launchIntent != null) {
            // Only the handoff parser sees incoming configuration data.
            setIntent(Intent(this, MainActivity::class.java))
        }
        // Only an in-memory generation exists before the framework callback chain. A restored
        // result can be buffered during super.onCreate, but process/Store bootstrap cannot begin
        // until frameworkCreated is called after super returns.
        val framework = AndroidFrameworkActivityVpnPermissionLauncher(this)
        val generation = composition.vpnPermissionLifecycle.created(
            launcher = framework,
            permissionObserver = AndroidActivityVpnPermissionGrantObserver(
                framework::observeGrant,
            ),
        )
        vpnPermissionGeneration = generation
        try {
            // Attach before FlutterActivity may configure the engine and accept the first binary
            // exchange. The session is not resumed yet, so an early Activity launch fails closed
            // with a complete broker receipt instead of creating an orphan pending request.
            activityRequestLifecycle = AndroidNetpilotActivityRequestProcessRuntime.attachActivity(this)
            super.onCreate(savedInstanceState)
            applyLightBars()
            composition.vpnPermissionLifecycle.frameworkCreated(generation)
            if (
                launchIntent != null && savedInstanceState == null &&
                launchIntent.flags and Intent.FLAG_ACTIVITY_LAUNCHED_FROM_HISTORY == 0
            ) {
                launchHandoffs.receive(launchIntent, applicationContext.contentResolver)
            }
        } catch (failure: Throwable) {
            launchHandoffs.close()
            qrScanner?.close()
            subscriptionPrivacy?.close()
            activityRequestLifecycle?.detach()
            activityRequestLifecycle = null
            composition.vpnPermissionLifecycle.destroyed(generation)
            vpnPermissionGeneration = null
            composition.abortCreate()
            throw failure
        }
    }

    override fun onNewIntent(intent: Intent) {
        val isHandoff = launchHandoffs.handles(intent)
        super.onNewIntent(if (isHandoff) Intent(this, MainActivity::class.java) else intent)
        if (isHandoff) launchHandoffs.receive(intent, applicationContext.contentResolver)
    }

    private fun applyLightBars() {
        val controller = WindowCompat.getInsetsController(window, window.decorView)
        configureAndroidLightBars(Build.VERSION.SDK_INT,
            { window.isNavigationBarContrastEnforced = false },
            { controller.isAppearanceLightStatusBars = true },
            { controller.isAppearanceLightNavigationBars = true })
    }

    override fun onWindowFocusChanged(hasFocus: Boolean) {
        super.onWindowFocusChanged(hasFocus)
        if (hasFocus) applyLightBars()
    }

    override fun onConfigurationChanged(newConfig: Configuration) {
        super.onConfigurationChanged(newConfig)
        applyLightBars()
    }

    override fun onPostResume() {
        super.onPostResume()
        // FlutterActivity reapplies its system overlays in super.onPostResume().
        applyLightBars()
    }

    override fun onStart() {
        super.onStart()
        composition.setVisible(true)
        AndroidStallHints.enterForeground(this)
    }

    override fun onStop() {
        composition.setVisible(false)
        AndroidStallHints.visibleActivities.decrementAndGet()
        super.onStop()
    }

    override fun onResume() {
        super.onResume()
        activityRequestLifecycle?.onResume()
        val generation = vpnPermissionGeneration ?: return
        // The lifecycle worker first proves that an exact durable request is awaiting a callback.
        // Only that branch may hand one VpnService.prepare observation back to this main thread.
        composition.vpnPermissionLifecycle.resumed(generation)
    }

    override fun onPause() {
        // Close the synchronous launch gate before the Android framework pauses this Activity.
        activityRequestLifecycle?.onPause()
        vpnPermissionGeneration?.let(composition.vpnPermissionLifecycle::paused)
        super.onPause()
    }

    override fun dispatchTouchEvent(event: MotionEvent): Boolean {
        composition.recordMotionAction(event.actionMasked)
        return super.dispatchTouchEvent(event)
    }

    override fun configureFlutterEngine(flutterEngine: FlutterEngine) {
        super.configureFlutterEngine(flutterEngine)
        composition.configureControlV1(
            flutterEngine.dartExecutor.binaryMessenger,
        )
        launchHandoffs.register(flutterEngine.dartExecutor.binaryMessenger)
        qrScanner?.close()
        qrScanner = AndroidQrScanChannel(this, flutterEngine.dartExecutor.binaryMessenger, qrHandoff)
        subscriptionPrivacy?.close()
        subscriptionPrivacy = AndroidSubscriptionPrivacyChannel(this, flutterEngine.dartExecutor.binaryMessenger)
    }

    override fun onFlutterUiDisplayed() {
        super.onFlutterUiDisplayed()
        firstFlutterUi.countDown()
        composition.onFlutterUiDisplayed()
    }

    /** Connected-test readiness boundary; it never blocks the Android or Flutter main thread. */
    internal fun awaitFirstFlutterUi(timeoutMs: Long): Boolean =
        firstFlutterUi.await(timeoutMs, TimeUnit.MILLISECONDS)

    @Deprecated("Used to retain unconsumed launch handoffs across Activity recreation.")
    override fun onRetainNonConfigurationInstance(): Any = RetainedHandoffs(launchHandoffs.inbox, qrHandoff)

    override fun onSaveInstanceState(outState: Bundle) {
        super.onSaveInstanceState(outState)
        outState.putString(AndroidQrScanHandoff.REQUEST, qrHandoff.token)
        outState.putString(LAUNCH_HANDOFF_KEY, launchHandoffs.inbox.restorationKey)
    }

    override fun onDestroy() {
        if (isFinishing) launchHandoffs.close() else launchHandoffs.detach()
        qrScanner?.close()
        qrScanner = null
        subscriptionPrivacy?.close()
        subscriptionPrivacy = null
        composition.beginDestroy()
        activityRequestLifecycle?.detach()
        activityRequestLifecycle = null
        vpnPermissionGeneration?.let(composition.vpnPermissionLifecycle::destroyed)
        vpnPermissionGeneration = null
        // Preserve already-enqueued detach behind any in-flight bootstrap; reject later work.
        composition.close()
        super.onDestroy()
    }

    override fun onRequestPermissionsResult(
        requestCode: Int,
        permissions: Array<out String>,
        grantResults: IntArray,
    ) {
        super.onRequestPermissionsResult(requestCode, permissions, grantResults)
        if (requestCode == AndroidActivityRequestFrameworkLauncher.NOTIFICATION_PERMISSION_REQUEST_CODE) {
            val granted = notificationPermissionDecision(permissions, grantResults)
            activityRequestLifecycle?.onRequestPermissionsResult(
                requestCode,
                granted,
            )
            if (granted == true) AndroidAppWidgetUpdater.request(applicationContext)
        }
    }

    @Deprecated("Deprecated in Android framework; FlutterActivity still supports this callback.")
    override fun onActivityResult(requestCode: Int, resultCode: Int, data: Intent?) {
        if (AndroidHostVpnPermissionPolicy.manages(requestCode)) {
            val granted = resultCode == Activity.RESULT_OK
            captureDurableVpnPermissionResult(
                requestCode = requestCode,
                granted = granted,
            )
            if (granted) AndroidAppWidgetUpdater.request(applicationContext)
            super.onActivityResult(requestCode, resultCode, data)
            return
        }
        super.onActivityResult(requestCode, resultCode, data)
        if (requestCode == AndroidQrScanChannel.REQUEST_CODE) {
            qrHandoff.receive(resultCode, data) { subscription ->
                val inbox = launchHandoffs.inbox
                inbox.complete(inbox.begin(), subscription)
            }
            return
        }
        if (requestCode == AndroidActivityRequestFrameworkLauncher.DIAGNOSTICS_EXPORT_REQUEST_CODE) {
            val destination = data?.data
            when (
                val callback = activityRequestLifecycle?.onDiagnosticsExportActivityResult(
                    requestCode = requestCode,
                    successful = resultCode == Activity.RESULT_OK,
                    destinationURI = destination?.toString(),
                )
            ) {
                is AndroidDiagnosticsExportWriteClaimResult.Claimed -> {
                    if (destination != null) {
                        AndroidNetpilotActivityRequestProcessRuntime.submitDiagnosticsExportWrite(
                            context = applicationContext,
                            destination = destination,
                            claim = callback.claim,
                        )
                    }
                }
                is AndroidDiagnosticsExportWriteClaimResult.Rejected,
                is AndroidDiagnosticsExportWriteClaimResult.Terminalized,
                null,
                -> Unit
            }
            return
        }
        if (requestCode == AndroidActivityRequestFrameworkLauncher.PROFILE_FILE_REQUEST_CODE) {
            val source = data?.data
            when (
                val callback = activityRequestLifecycle?.onProfileFileActivityResult(
                    requestCode = requestCode,
                    successful = resultCode == Activity.RESULT_OK,
                    sourceURI = source?.toString(),
                )
            ) {
                is AndroidProfileFileReadClaimResult.Claimed -> {
                    if (source != null) {
                        AndroidNetpilotActivityRequestProcessRuntime.submitProfileFileRead(
                            context = applicationContext,
                            source = source,
                            claim = callback.claim,
                        )
                    }
                }
                is AndroidProfileFileReadClaimResult.Rejected,
                is AndroidProfileFileReadClaimResult.Terminalized,
                null,
                -> Unit
            }
            return
        }
    }

    private fun captureDurableVpnPermissionResult(
        requestCode: Int,
        granted: Boolean,
    ) {
        val generation = vpnPermissionGeneration
        val admission = if (generation == null) {
            AndroidPlatformActivityVpnPermissionCallbackAdmission.RejectedStaleLifecycle
        } else {
            composition.vpnPermissionLifecycle.captureCallback(generation, requestCode, granted)
        }
        composition.frameworkEvents.present(admission)
    }
}
