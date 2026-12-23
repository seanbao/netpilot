package app.netpilot.android

import java.security.MessageDigest
import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertThrows
import org.junit.Test

class UpgradeProjectionDigestTest {
    private val first = """{"counter":18446744073709551615,"name":"中文\u003c\u003e"}"""
    private val second = """{"counter":9007199254740993,"name":"quoted \"Entries\":null"}"""
    private fun hash(text: String) =
        MessageDigest.getInstance("SHA-256").digest(text.toByteArray()).joinToString("") { "%02x".format(it.toInt() and 255) }

    private val rows = listOf(first, second).associateBy(::hash)
    private fun projection(active: String, saved: String?, index: String = ""): String {
        val backup = if (saved == null) "null" else """{"ID":"retained","Entries":$saved}"""
        return """{"owner":18446744073709551615,"runtime_scoped_target_cache":{"Entries":$active,"Barriers":[],"Saved":$backup},"profiles":{"unicode":"原配置\u0026proxy"}$index}"""
    }

    private fun indexed(active: String, saved: String, hasBackup: Boolean) = projection(
        "null", if (hasBackup) "null" else null,
        ""","runtime_target_evidence_index":{"active":$active,"saved":$saved}""",
    )

    private fun digest(text: String, read: (String) -> ByteArray = { rows.getValue(it).toByteArray() }) =
        UpgradeProjectionDigest.sha256(text.toByteArray(), JSONObject(text), read)

    @Test fun retainsExactBytesAcrossBothGenerationsAndUndo() {
        val a = hash(first)
        val b = hash(second)
        val old = projection("[$first,$second]", "[$second]")
        val new = indexed("""["$a","$b"]""", """["$b"]""", true)
        assertEquals("sha256:" + hash(old), digest(old) { error("legacy should not touch linked rows") })
        assertEquals(digest(old), digest(new))
        assertEquals(digest(projection("[]", null)), digest(indexed("[]", "null", false)))
        assertEquals(digest(projection("null", "[]")), digest(indexed("null", "[]", true)))
    }

    @Test fun recentHistoryAndScopedEvidenceReconstructTheExactInlineOrder() {
        val header = """{"scopes":[{"label":"escape \\ \" } { "},{}],"events":1"""
        val ledger = """"runtime_target_learning":$header"""
        val old = """{$ledger,"recent_events":[$first,$second]},"profiles":{}}"""
        val new = """{$ledger},"profiles":{},"runtime_target_evidence_index":{"active":null,"saved":null,"recent":["${hash(first)}","${hash(second)}"]}}"""
        assertEquals(digest(old), digest(new))
        val raw = """"runtime_scoped_target_cache":{"Entries":[$second],"Saved":{"Entries":[$first]}},"""
        val compact = """"runtime_scoped_target_cache":{"Entries":null,"Saved":{"Entries":null}},"""
        val combined = "{$compact" + new.drop(1)
            .replace("\"active\":null", """"active":["${hash(second)}"]""")
            .replace("\"saved\":null", """"saved":["${hash(first)}"]""")
        assertEquals(digest("{$raw" + old.drop(1)), digest(combined))
    }

    @Test fun rejectsCorruptOrMisplacedEvidence() {
        val keys = """["${hash(first)}"]"""
        assertThrows(IllegalStateException::class.java) {
            digest(indexed(keys, "null", false)) { second.toByteArray() }
        }
        assertThrows(IllegalStateException::class.java) { digest(indexed("[]", keys, false)) }
        assertThrows(IllegalStateException::class.java) { digest(indexed("""["not-a-hash"]""", "null", false)) }
    }
}
