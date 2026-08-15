package app.netpilot.android

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidCoreStateVersionTest {
    @Test
    fun numericOrderingIsScopedToOneCanonicalLineage() {
        val version = testCoreStateVersion(7)

        assertTrue(testCoreStateVersion(8).covers(version))
        assertFalse(testCoreStateVersion(8, TEST_OTHER_CORE_LINEAGE).covers(version))
        assertEquals(testCoreStateVersionProto(7), version.toProto())
    }
}
