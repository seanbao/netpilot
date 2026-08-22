package app.netpilot.android

/** The two existing UI producers; this grants no URI or deletion authority. */
internal object OwnedSafExportNames {
    private val diagnostics = Regex("^netpilot-diagnostics-[0-9]{8}-[0-9]{6}\\.txt$")
    private val backup = Regex("^netpilot-backup-[0-9]{13}\\.txt$")
    fun accepted(value: String): Boolean = diagnostics.matches(value) || backup.matches(value)
}
