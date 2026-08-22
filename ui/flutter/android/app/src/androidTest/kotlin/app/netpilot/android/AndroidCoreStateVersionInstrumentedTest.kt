package app.netpilot.android

import androidx.test.ext.junit.runners.AndroidJUnit4
import app.netpilot.contract.v1.StateVersion
import org.junit.Assert.assertFalse
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith

@RunWith(AndroidJUnit4::class)
class AndroidCoreStateVersionInstrumentedTest {
    @Test
    fun partialVersionsFailClosedAndGenerationOrderingIsLineageScoped() {
        val lineageOnly = StateVersion.newBuilder()
            .setLineage(INSTRUMENTED_TEST_CORE_LINEAGE)
            .build()
        val generationOnly = StateVersion.newBuilder()
            .setGeneration(17)
            .build()

        listOf(lineageOnly, generationOnly).forEach { partial ->
            assertThrows(AndroidControlV1ProviderDataException::class.java) {
                canonicalCoreStateVersion(
                    present = true,
                    version = partial,
                    field = "instrumented.state_version",
                )
            }
        }

        assertTrue(instrumentedCoreStateVersion(18).covers(instrumentedCoreStateVersion(17)))
        assertFalse(
            instrumentedCoreStateVersion(18).covers(
                instrumentedCoreStateVersion(17, INSTRUMENTED_TEST_OTHER_CORE_LINEAGE),
            ),
        )
    }
}
