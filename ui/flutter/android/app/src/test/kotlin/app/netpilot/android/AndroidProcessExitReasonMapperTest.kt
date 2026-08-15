package app.netpilot.android

import android.app.ApplicationExitInfo
import android.os.Build
import org.junit.Assert.assertEquals
import org.junit.Test

class AndroidProcessExitReasonMapperTest {
    @Test
    fun returnsUnavailableBeforeApplicationExitInfoIsSupported() {
        assertEquals(
            "unavailable",
            AndroidProcessExitReasonMapper.name(
                ApplicationExitInfo.REASON_ANR,
                sdkInt = Build.VERSION_CODES.Q,
            ),
        )
    }

    @Test
    fun mapsStandardAndroidExitReasons() {
        val sdk = Build.VERSION_CODES.R

        assertEquals("anr", AndroidProcessExitReasonMapper.name(ApplicationExitInfo.REASON_ANR, sdk))
        assertEquals("crash", AndroidProcessExitReasonMapper.name(ApplicationExitInfo.REASON_CRASH, sdk))
        assertEquals(
            "crash_native",
            AndroidProcessExitReasonMapper.name(ApplicationExitInfo.REASON_CRASH_NATIVE, sdk),
        )
        assertEquals(
            "dependency_died",
            AndroidProcessExitReasonMapper.name(ApplicationExitInfo.REASON_DEPENDENCY_DIED, sdk),
        )
        assertEquals(
            "excessive_resource_usage",
            AndroidProcessExitReasonMapper.name(ApplicationExitInfo.REASON_EXCESSIVE_RESOURCE_USAGE, sdk),
        )
        assertEquals(
            "exit_self",
            AndroidProcessExitReasonMapper.name(ApplicationExitInfo.REASON_EXIT_SELF, sdk),
        )
        assertEquals(
            "initialization_failure",
            AndroidProcessExitReasonMapper.name(ApplicationExitInfo.REASON_INITIALIZATION_FAILURE, sdk),
        )
        assertEquals(
            "low_memory",
            AndroidProcessExitReasonMapper.name(ApplicationExitInfo.REASON_LOW_MEMORY, sdk),
        )
        assertEquals("other", AndroidProcessExitReasonMapper.name(ApplicationExitInfo.REASON_OTHER, sdk))
        assertEquals(
            "permission_change",
            AndroidProcessExitReasonMapper.name(ApplicationExitInfo.REASON_PERMISSION_CHANGE, sdk),
        )
        assertEquals(
            "signaled",
            AndroidProcessExitReasonMapper.name(ApplicationExitInfo.REASON_SIGNALED, sdk),
        )
        assertEquals("unknown", AndroidProcessExitReasonMapper.name(ApplicationExitInfo.REASON_UNKNOWN, sdk))
        assertEquals(
            "user_requested",
            AndroidProcessExitReasonMapper.name(ApplicationExitInfo.REASON_USER_REQUESTED, sdk),
        )
        assertEquals(
            "user_stopped",
            AndroidProcessExitReasonMapper.name(ApplicationExitInfo.REASON_USER_STOPPED, sdk),
        )
    }

    @Test
    fun keepsUnknownVendorCodesMachineReadable() {
        assertEquals(
            "reason_40",
            AndroidProcessExitReasonMapper.name(40, sdkInt = Build.VERSION_CODES.R),
        )
    }
}
