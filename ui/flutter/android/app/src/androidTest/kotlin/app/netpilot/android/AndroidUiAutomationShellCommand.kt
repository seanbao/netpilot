package app.netpilot.android

import android.util.Base64

/**
 * [android.app.UiAutomation.executeShellCommand] ultimately delegates to
 * `Runtime.exec(String)`, so quotes and whitespace are tokenized before `/system/bin/sh` sees
 * them. Passing `sh -c 'complex script'` therefore does not preserve the script as one argv
 * element.
 *
 * Encode the script and use a whitespace-free shell bootstrap. The only literal whitespace in
 * the returned command separates `sh`, `-c`, and the single bootstrap argument.
 */
internal fun encodedUiAutomationShellCommand(script: String): String {
    require('\u0000' !in script) { "shell script must not contain NUL" }
    val payload = Base64.encodeToString(
        "exec 2>&1\n$script".toByteArray(Charsets.UTF_8),
        Base64.NO_WRAP,
    )
    return "sh -c echo\${IFS}$payload|base64\${IFS}-d|sh"
}
