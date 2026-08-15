package app.netpilot.android

import org.junit.Assert.assertEquals
import org.junit.Assert.assertSame
import org.junit.Test

class AndroidMainActivityFrameworkEventPresenterTest {
    @Test
    fun `callback admission presentation preserves observable diagnostics`() {
        val sink = RecordingSink()
        val presenter = AndroidMainActivityFrameworkEventPresenter(sink)

        AndroidPlatformActivityVpnPermissionCallbackAdmission.entries.forEach(presenter::present)

        assertEquals(
            listOf(
                "durable VPN permission callback buffered for background capture",
                "duplicate VPN permission callback already buffered",
                "VPN permission callback targeted a stale Activity and was ignored",
            ),
            sink.events,
        )
        assertEquals(
            listOf("conflicting VPN permission callback duplicate rejected"),
            sink.failures.map { it.first },
        )
    }

    @Test
    fun `lifecycle presentation maps callback resume and failure without state access`() {
        val sink = RecordingSink()
        val presenter = AndroidMainActivityFrameworkEventPresenter(sink)
        val failure = IllegalStateException("database unavailable")

        presenter.present(
            AndroidPlatformActivityVpnPermissionLifecycleEvent.Callback(
                AndroidPlatformActivityVpnPermissionCallbackResult.Unmatched,
            ),
        )
        presenter.present(
            AndroidPlatformActivityVpnPermissionLifecycleEvent.Callback(
                AndroidPlatformActivityVpnPermissionCallbackResult.DeferredDuplicate,
            ),
        )
        presenter.present(
            AndroidPlatformActivityVpnPermissionLifecycleEvent.Callback(
                AndroidPlatformActivityVpnPermissionCallbackResult.RejectedConflictingDuplicate,
            ),
        )
        presenter.present(
            AndroidPlatformActivityVpnPermissionLifecycleEvent.Resume(
                "activity-resumed",
                AndroidPlatformActivityVpnPermissionResumeResult.StaleAttachment,
            ),
        )
        presenter.present(
            AndroidPlatformActivityVpnPermissionLifecycleEvent.Resume(
                "framework-created",
                AndroidPlatformActivityVpnPermissionResumeResult.Idle,
            ),
        )
        presenter.present(
            AndroidPlatformActivityVpnPermissionLifecycleEvent.Failure(
                "permission-callback",
                failure,
            ),
        )

        assertEquals(
            listOf(
                "unmatched managed VPN permission callback ignored",
                "duplicate VPN permission callback deferred while capture is active",
                "stale VPN permission Activity resume ignored at activity-resumed",
            ),
            sink.events,
        )
        assertEquals(
            listOf(
                "conflicting VPN permission callback duplicate rejected",
                "durable VPN permission permission-callback failed: database unavailable",
            ),
            sink.failures.map { it.first },
        )
        assertSame(failure, sink.failures.last().second)
    }

    @Test
    fun `failure without message uses throwable type`() {
        val sink = RecordingSink()
        val presenter = AndroidMainActivityFrameworkEventPresenter(sink)
        val failure = MarkerFailure()

        presenter.present(
            AndroidPlatformActivityVpnPermissionLifecycleEvent.Failure("bootstrap", failure),
        )

        assertEquals(
            "durable VPN permission bootstrap failed: ${failure.javaClass.simpleName}",
            sink.failures.single().first,
        )
        assertSame(failure, sink.failures.single().second)
    }

    private class RecordingSink : AndroidMainActivityFrameworkEventSink {
        val events = mutableListOf<String>()
        val failures = mutableListOf<Pair<String, Throwable?>>()

        override fun recordEvent(message: String) {
            events += message
        }

        override fun recordFailure(message: String, failure: Throwable?) {
            failures += message to failure
        }
    }

    private class MarkerFailure : IllegalStateException()
}
