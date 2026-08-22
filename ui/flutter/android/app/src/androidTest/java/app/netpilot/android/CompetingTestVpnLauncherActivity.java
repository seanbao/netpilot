package app.netpilot.android;

import android.app.Activity;
import android.content.Intent;
import android.net.VpnService;
import android.os.Build;
import android.os.Bundle;
import android.util.Log;

/** Foreground launcher that lets a user-like second app start its test-only VpnService on MIUI. */
public final class CompetingTestVpnLauncherActivity extends Activity {
    private static final int VPN_CONSENT_REQUEST = 49002;
    private String takeoverNonce;

    @Override
    protected void onCreate(Bundle savedInstanceState) {
        super.onCreate(savedInstanceState);
        takeoverNonce = getIntent().getStringExtra(CompetingTestVpnService.EXTRA_TAKEOVER_NONCE);
        if (takeoverNonce == null
                || !CompetingTestVpnService.SAFE_NONCE.matcher(takeoverNonce).matches()) {
            Log.e(CompetingTestVpnService.LOG_TAG, "competing VPN launcher received invalid nonce");
            finishAndRemoveTask();
            return;
        }
        Intent consent = VpnService.prepare(this);
        if (consent != null) {
            Log.i(
                    CompetingTestVpnService.LOG_TAG,
                    "NETPILOT_COMPETING_VPN_CONSENT_REQUIRED nonce=" + takeoverNonce);
            startActivityForResult(consent, VPN_CONSENT_REQUEST);
            return;
        }
        startCompetingVpn();
    }

    @Override
    protected void onActivityResult(int requestCode, int resultCode, Intent data) {
        super.onActivityResult(requestCode, resultCode, data);
        if (requestCode != VPN_CONSENT_REQUEST) {
            return;
        }
        if (resultCode != RESULT_OK) {
            Log.e(
                    CompetingTestVpnService.LOG_TAG,
                    "NETPILOT_COMPETING_VPN_CONSENT_REJECTED nonce=" + takeoverNonce
                            + " result=" + resultCode);
            finishAndRemoveTask();
            return;
        }
        startCompetingVpn();
    }

    private void startCompetingVpn() {
        Intent service = new Intent(this, CompetingTestVpnService.class)
                .putExtra(CompetingTestVpnService.EXTRA_TAKEOVER_NONCE, takeoverNonce);
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.O) {
            startForegroundService(service);
        } else {
            startService(service);
        }
        Log.i(
                CompetingTestVpnService.LOG_TAG,
                "NETPILOT_COMPETING_VPN_LAUNCHER_STARTED nonce=" + takeoverNonce);
        finishAndRemoveTask();
    }
}
