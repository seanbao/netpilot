package app.netpilot.android

import app.netpilot.contract.v1.StateVersion

/** Durable Core snapshot identity. Numeric ordering is valid only inside one lineage. */
internal data class AndroidCoreStateVersion(
    val lineage: String,
    val generation: Long,
) {
    init {
        require(LINEAGE_PATTERN.matches(lineage)) { "Core state lineage is not canonical" }
        require(generation > 0) { "Core state generation must be positive" }
    }

    fun sameLineage(other: AndroidCoreStateVersion): Boolean = lineage == other.lineage

    fun covers(minimum: AndroidCoreStateVersion): Boolean =
        sameLineage(minimum) && generation >= minimum.generation

    fun toProto(): StateVersion = StateVersion.newBuilder()
        .setLineage(lineage)
        .setGeneration(generation)
        .build()

    companion object {
        private val LINEAGE_PATTERN = Regex("s1:[0-9a-f]{32}")

        fun isCanonical(lineage: String, generation: Long): Boolean =
            LINEAGE_PATTERN.matches(lineage) && generation > 0

        fun fromProto(version: StateVersion, field: String): AndroidCoreStateVersion {
            if (!isCanonical(version.lineage, version.generation)) {
                throw AndroidControlV1ProviderDataException(
                    field,
                    "$field must contain a canonical positive StateVersion",
                )
            }
            return AndroidCoreStateVersion(version.lineage, version.generation)
        }
    }
}
