package app.netpilot.android

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidVpnServiceVerifiedFrameworkStartEvidenceTest {
    @Test
    fun recordsOnlyImmutableVerifiedCallbackMetadata() {
        val store = AndroidVpnServiceVerifiedFrameworkStartEvidenceStore(capacity = 2)

        val value = store.record(
            processID = 101,
            startID = 7,
            frameworkFlags = 0x1,
            kind = AndroidVpnServiceVerifiedFrameworkStart.Kind.DurableDispatch,
            recordedUnixMs = 1_700_000_000_100,
            recordedElapsedRealtimeMs = 10_000,
        )

        assertEquals(1, value.ordinal)
        assertTrue(value.redelivered)
        assertFalse(value.retry)
        assertEquals(listOf(value), store.snapshot())
    }

    @Test
    fun derivesRedeliveryAndRetryFromTheExactFrameworkFlags() {
        val store = AndroidVpnServiceVerifiedFrameworkStartEvidenceStore()

        val value = store.record(
            processID = 202,
            startID = 8,
            frameworkFlags = 0x3,
            kind = AndroidVpnServiceVerifiedFrameworkStart.Kind.DurableRecovery,
            recordedUnixMs = 1_700_000_000_200,
            recordedElapsedRealtimeMs = 20_000,
        )

        assertTrue(value.redelivered)
        assertTrue(value.retry)
    }

    @Test
    fun stickyRecoveryHasAnExplicitNonRedeliveryEvidenceKind() {
        val store = AndroidVpnServiceVerifiedFrameworkStartEvidenceStore()

        val value = store.record(
            processID = 203,
            startID = 9,
            frameworkFlags = 0,
            kind = AndroidVpnServiceVerifiedFrameworkStart.Kind.StickyRecovery,
            recordedUnixMs = 1_700_000_000_250,
            recordedElapsedRealtimeMs = 25_000,
        )

        assertEquals("sticky_recovery", value.kind.wireValue)
        assertFalse(value.redelivered)
        assertFalse(value.retry)
    }

    @Test
    fun keepsAProcessBoundedMonotonicHistory() {
        val store = AndroidVpnServiceVerifiedFrameworkStartEvidenceStore(capacity = 2)

        repeat(3) { index ->
            store.record(
                processID = 303,
                startID = index + 1,
                frameworkFlags = 0,
                kind = AndroidVpnServiceVerifiedFrameworkStart.Kind.DurableRecovery,
                recordedUnixMs = 1_700_000_000_300 + index,
                recordedElapsedRealtimeMs = 30_000 + index.toLong(),
            )
        }

        assertEquals(listOf(2L, 3L), store.snapshot().map { it.ordinal })
    }

    @Test
    fun rejectsInvalidFrameworkMetadata() {
        val store = AndroidVpnServiceVerifiedFrameworkStartEvidenceStore()

        assertThrows(IllegalArgumentException::class.java) {
            store.record(
                processID = 0,
                startID = 1,
                frameworkFlags = 0,
                kind = AndroidVpnServiceVerifiedFrameworkStart.Kind.DurableDispatch,
                recordedUnixMs = 1,
                recordedElapsedRealtimeMs = 1,
            )
        }
    }
}
