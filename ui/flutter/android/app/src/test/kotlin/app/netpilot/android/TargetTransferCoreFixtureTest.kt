package app.netpilot.android

import app.netpilot.contract.v1.RequestEnvelope
import app.netpilot.contract.v1.ResponseEnvelope
import app.netpilot.contract.v1.SchemaMetadata
import app.netpilot.contract.v1.RuntimeTargetEvidenceDetail
import org.junit.Assert.*
import org.junit.Test

class TargetTransferCoreFixtureTest {
    @Test
    fun `actual native stopped trials cross Android without becoming success`() {
        // Current positive captures use independent Rule consent and OP162.
        // The unmodified implicit-era bytes remain strict negative controls.
        ScopedTransferStopNativeCoreFixtureTest().verifyCurrentStoppedDirections()
    }

    @Test
    fun `transfer rows cannot hide mixed missing or cross-target detail`() {
        val root = "/target_transfer_continuation_core/proxy_to_direct_repeated/adopted"
        val request = requireNotNull(javaClass.getResourceAsStream("$root.request.pb")).use { RequestEnvelope.parseFrom(it) }
        val response = requireNotNull(javaClass.getResourceAsStream("$root.response.pb")).use { ResponseEnvelope.parseFrom(it) }
        for (invalid in listOf("mixed", "missing", "other_target", "summary_page")) {
            val result = response.execute.toBuilder()
            val page = result.readRuntimeTargetEvidence.toBuilder()
            val item = page.getItems(0).toBuilder()
            when (invalid) {
                "mixed" -> item.setDetail(RuntimeTargetEvidenceDetail.getDefaultInstance())
                "missing" -> item.clearTransfer()
                "other_target" -> item.setTarget(item.target.toBuilder().setTarget(item.target.target.toBuilder().setValue("other.example")))
                "summary_page" -> page.clearSelectedTarget()
            }
            page.setItems(0, item)
            result.setReadRuntimeTargetEvidence(page)
            val command = request.execute.toBuilder()
            if (invalid == "summary_page") {
                val read = command.readRuntimeTargetEvidence.toBuilder()
                read.setFirstPage(read.firstPage.toBuilder().clearTarget())
                command.setReadRuntimeTargetEvidence(read)
            }
            assertThrows(invalid, AndroidControlV1ProviderDataException::class.java) {
                AndroidRuntimeTargetValidation.result(command.build(), result.build())
            }
        }
    }

    @Test
    fun `native repeated transfer records pass the production Android result boundary`() {
        ScopedTransferRepeatedNativeCoreFixtureTest().verifyCurrentRepeatedDirections()
    }

    @Test
    fun `real Core typed transfer row preserves finite trial and separate frozen continuation`() {
        // Current transfer authority is independently scoped OP162, while an
        // ungranted original dial is a separate raw-only OP142 observation.
        // The current real producer covers both and the original finite ceiling.
        ScopedTransferPageNativeCoreFixtureTest().verifyFrozenCurrentPage()
    }
}
