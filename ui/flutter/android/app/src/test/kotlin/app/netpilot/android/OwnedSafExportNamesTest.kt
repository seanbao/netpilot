package app.netpilot.android

import org.junit.Assert.*
import org.junit.Test

class OwnedSafExportNamesTest {
    @Test fun acceptsTheTwoExistingProducerFileShapesOnly() {
        assertTrue(OwnedSafExportNames.accepted("netpilot-backup-1792938223751.txt"))
        assertTrue(OwnedSafExportNames.accepted("netpilot-diagnostics-20261026-123456.txt"))
    }

    @Test fun genericNamesPathsProviderRenamesAndInvalidLengthsCannotCreateObligations() {
        for (name in listOf("", "backup.txt", "netpilot-backup-179293822375.txt", "netpilot-backup-17929382237510.txt",
                "netpilot-backup-1792938223751.txt/child", "../netpilot-backup-1792938223751.txt",
                "netpilot-backup-1792938223751.txt\n", " netpilot-backup-1792938223751.txt",
                "netpilot-backup-1792938223751 (1).txt", "netpilot-backup-1792938223751.plain",
                "netpilot-diagnostics-20261026-12345.txt", "netpilot-diagnostics-20261026-123456.txt\u0000")) {
            assertFalse(name, OwnedSafExportNames.accepted(name))
        }
    }
}
