package app.netpilot.android

import android.content.ComponentName
import android.content.pm.PackageManager
import androidx.test.ext.junit.runners.AndroidJUnit4
import androidx.test.platform.app.InstrumentationRegistry
import androidx.work.Configuration
import androidx.work.WorkManager
import androidx.startup.InitializationProvider
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith

/** Proves the installed manifest keeps WorkManager durable but removes eager cold-start work. */
@RunWith(AndroidJUnit4::class)
class WorkManagerLazyInitializationInstrumentedTest {
    @Test
    fun installedApplicationProvidesLazyWorkManagerWithoutTheEagerInitializer() {
        val context = InstrumentationRegistry.getInstrumentation().targetContext
        val application = context.applicationContext
        assertTrue(application is NetpilotApplication)
        assertTrue(application is Configuration.Provider)

        @Suppress("DEPRECATION")
        val providerInfo =
            context.packageManager.getProviderInfo(
                ComponentName(context, InitializationProvider::class.java),
                PackageManager.GET_META_DATA,
            )
        assertFalse(
            "merged manifest must remove WorkManagerInitializer",
            providerInfo.metaData?.containsKey(WORK_MANAGER_INITIALIZER) == true,
        )
        assertFalse(
            "the AndroidX Startup provider must remain private to this application",
            providerInfo.exported,
        )

        // This remains valid whether an earlier test has already initialized the singleton:
        // the installed Application contract must always make first-use initialization legal.
        assertNotNull(WorkManager.getInstance(context))
    }

    private companion object {
        const val WORK_MANAGER_INITIALIZER = "androidx.work.WorkManagerInitializer"
    }
}
