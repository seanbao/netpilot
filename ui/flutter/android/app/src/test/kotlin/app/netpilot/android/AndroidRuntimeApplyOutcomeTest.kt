package app.netpilot.android

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Test

class AndroidRuntimeApplyOutcomeTest {
    @Test
    fun `sanitize error removes HTTP credentials query and fragment but keeps diagnostic route`() {
        val sanitized = AndroidRuntimeApplyOutcome.sanitizeError(
            "provider failed: " +
                "https://alice:secret@rules.example:8443/catalog/cn.mrs" +
                "?token=private&channel=beta#signed " +
                "then http://mirror.example/rules/list.yaml?key=hidden#v2",
        )

        assertEquals(
            "provider failed: " +
                "https://rules.example:8443/catalog/cn.mrs " +
                "then http://mirror.example/rules/list.yaml",
            sanitized,
        )
        listOf("alice", "secret", "token", "private", "channel", "beta", "key", "hidden", "signed")
            .forEach { secret ->
                assertFalse("sanitized error leaked $secret", sanitized.contains(secret))
            }
    }

    @Test
    fun `sanitize error preserves ordinary text and URL punctuation`() {
        assertEquals(
            "native operation failed: context deadline exceeded",
            AndroidRuntimeApplyOutcome.sanitizeError(
                "native operation failed:\ncontext\tdeadline exceeded",
            ),
        )
        assertEquals(
            "download https://rules.example/path failed; retry",
            AndroidRuntimeApplyOutcome.sanitizeError(
                "download https://rules.example/path?token=secret failed; retry",
            ),
        )
    }

    @Test
    fun `Netpilot log text removes URL secrets from messages and stack traces`() {
        val sanitized = sanitizeNetpilotLogText(
            "start failed https://user:password@rules.example/provider.mrs?token=secret#signed\n" +
                "at downloader(https://mirror.example/fallback.yaml?auth=hidden)",
        )

        assertEquals(
            "start failed https://rules.example/provider.mrs\n" +
                "at downloader(https://mirror.example/fallback.yaml)",
            sanitized,
        )
    }
}
