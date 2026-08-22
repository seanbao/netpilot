package app.netpilot.android

import app.netpilot.contract.v1.StateVersion

internal const val INSTRUMENTED_TEST_CORE_LINEAGE = "s1:33333333333333333333333333333333"
internal const val INSTRUMENTED_TEST_OTHER_CORE_LINEAGE = "s1:44444444444444444444444444444444"

internal fun instrumentedCoreStateVersion(
    generation: Long,
    lineage: String = INSTRUMENTED_TEST_CORE_LINEAGE,
): AndroidCoreStateVersion = AndroidCoreStateVersion(lineage, generation)

internal fun canonicalCoreStateVersion(
    present: Boolean,
    version: StateVersion,
    field: String,
): AndroidCoreStateVersion {
    check(present) { "$field omitted StateVersion" }
    return AndroidCoreStateVersion.fromProto(version, field)
}
