package app.netpilot.android

import app.netpilot.contract.v1.StateVersion

internal const val TEST_CORE_LINEAGE = "s1:11111111111111111111111111111111"
internal const val TEST_OTHER_CORE_LINEAGE = "s1:22222222222222222222222222222222"

internal fun testCoreStateVersion(
    generation: Long,
    lineage: String = TEST_CORE_LINEAGE,
): AndroidCoreStateVersion = AndroidCoreStateVersion(lineage, generation)

internal fun testCoreStateVersionProto(
    generation: Long,
    lineage: String = TEST_CORE_LINEAGE,
): StateVersion = StateVersion.newBuilder()
    .setLineage(lineage)
    .setGeneration(generation)
    .build()

