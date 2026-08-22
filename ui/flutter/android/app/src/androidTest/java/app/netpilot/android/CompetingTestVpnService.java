package app.netpilot.android;

import android.app.Notification;
import android.app.NotificationChannel;
import android.app.NotificationManager;
import android.content.Intent;
import android.net.VpnService;
import android.os.Build;
import android.os.ParcelFileDescriptor;
import android.os.Process;
import android.util.Log;
import java.io.IOException;
import java.util.regex.Pattern;

/**
 * Test-APK-only VPN owner used to make Android revoke NetPilot through the real framework path.
 *
 * <p>This component deliberately uses only Android/Java runtime classes: an androidTest APK's
 * standalone component process does not inherit the target APK's Kotlin standard library.
 */
public final class CompetingTestVpnService extends VpnService {
    public static final String EXTRA_TAKEOVER_NONCE = "netpilotTakeoverNonce";
    public static final String LOG_TAG = "NetpilotCompetingVpn";
    public static final String ESTABLISHED_MARKER = "NETPILOT_COMPETING_VPN_ESTABLISHED";
    public static final String ESTABLISH_FAILURE_MARKER =
            "NETPILOT_COMPETING_VPN_ESTABLISH_FAILED";
    public static final String REVOKED_MARKER = "NETPILOT_COMPETING_VPN_REVOKED";
    public static final String NOTIFICATION_CHANNEL_ID = "netpilot_competing_vpn_test";
    public static final int NOTIFICATION_ID = 49_001;
    public static final Pattern SAFE_NONCE = Pattern.compile("[A-Za-z0-9._-]{16,96}");

    private ParcelFileDescriptor tunnel;
    private String takeoverNonce;

    @Override
    public void onCreate() {
        super.onCreate();
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
            NotificationManager manager = getSystemService(NotificationManager.class);
            manager.createNotificationChannel(
                    new NotificationChannel(
                            NOTIFICATION_CHANNEL_ID,
                            "NetPilot competing VPN test",
                            NotificationManager.IMPORTANCE_LOW));
        }
    }

    @Override
    public int onStartCommand(Intent intent, int flags, int startId) {
        String nonce = intent == null ? "" : intent.getStringExtra(EXTRA_TAKEOVER_NONCE);
        if (nonce == null || !SAFE_NONCE.matcher(nonce).matches()) {
            Log.e(LOG_TAG, ESTABLISH_FAILURE_MARKER + " invalid_nonce");
            stopSelf(startId);
            return START_NOT_STICKY;
        }
        startForeground(NOTIFICATION_ID, notification());
        closeTunnel();
        takeoverNonce = nonce;
        ParcelFileDescriptor established;
        try {
            established = new Builder()
                    .setSession("NetPilot competing VPN physical test")
                    .setMtu(1_500)
                    .addAddress("198.18.0.1", 32)
                    .addRoute("198.18.0.0", 15)
                    .establish();
        } catch (RuntimeException failure) {
            Log.e(
                    LOG_TAG,
                    ESTABLISH_FAILURE_MARKER + " nonce=" + nonce + " failure="
                            + failure.getClass().getSimpleName() + ":"
                            + String.valueOf(failure.getMessage()));
            established = null;
        }
        if (established == null) {
            Log.e(LOG_TAG, ESTABLISH_FAILURE_MARKER + " nonce=" + nonce
                    + " establish_returned_null");
            removeForegroundNotification();
            stopSelf(startId);
            return START_NOT_STICKY;
        }
        tunnel = established;
        Log.i(
                LOG_TAG,
                ESTABLISHED_MARKER + " nonce=" + nonce + " uid=" + Process.myUid()
                        + " fd=" + established.getFd());
        return START_NOT_STICKY;
    }

    @Override
    public void onRevoke() {
        Log.i(
                LOG_TAG,
                REVOKED_MARKER + " nonce=" + String.valueOf(takeoverNonce)
                        + " uid=" + Process.myUid());
        closeTunnel();
        removeForegroundNotification();
        stopSelf();
        super.onRevoke();
    }

    @Override
    public void onDestroy() {
        closeTunnel();
        removeForegroundNotification();
        super.onDestroy();
    }

    private void closeTunnel() {
        if (tunnel == null) {
            takeoverNonce = null;
            return;
        }
        try {
            tunnel.close();
        } catch (IOException failure) {
            Log.w(LOG_TAG, "could not close competing VPN descriptor", failure);
        } finally {
            tunnel = null;
            takeoverNonce = null;
        }
    }

    @SuppressWarnings("deprecation")
    private void removeForegroundNotification() {
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.N) {
            stopForeground(STOP_FOREGROUND_REMOVE);
        } else {
            stopForeground(true);
        }
    }

    @SuppressWarnings("deprecation")
    private Notification notification() {
        Notification.Builder builder;
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
            builder = new Notification.Builder(this, NOTIFICATION_CHANNEL_ID);
        } else {
            builder = new Notification.Builder(this);
        }
        return builder
                .setSmallIcon(android.R.drawable.stat_sys_warning)
                .setContentTitle("NetPilot competing VPN test")
                .setContentText(
                        "Holding a separate-package VPN for physical takeover verification")
                .setOngoing(true)
                .build();
    }
}
