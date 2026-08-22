package app.netpilot.android

import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue

internal const val EXECUTABLE_MIHOMO_TEST_CONTROLLER_SECRET =
    "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

/**
 * Fails before native validation when an executable test projection is missing the Host-owned
 * Clash API binding required by the Android Mihomo runtime.
 */
internal fun assertExecutableMihomoControllerContract(
    label: String,
    configYaml: String,
    expectedPort: Int,
    expectedSecret: String,
) {
    assertTrue("$label requested an unusable controller port", expectedPort in 1..65_535)
    assertTrue(
        "$label requested a non-canonical controller secret",
        Regex("[0-9a-f]{64}").matches(expectedSecret),
    )

    val controllerMatches = ROOT_EXTERNAL_CONTROLLER.findAll(configYaml).toList()
    assertEquals(
        "$label must contain exactly one root external-controller",
        1,
        controllerMatches.size,
    )
    assertEquals(
        "$label must retain the requested loopback controller",
        "127.0.0.1:$expectedPort",
        unquoteRootScalar(controllerMatches.single().groupValues[1]),
    )

    val secretMatches = ROOT_CONTROLLER_SECRET.findAll(configYaml).toList()
    assertEquals("$label must contain exactly one root secret", 1, secretMatches.size)
    assertEquals(
        "$label must retain the exact requested controller secret",
        expectedSecret,
        unquoteRootScalar(secretMatches.single().groupValues[1]),
    )
}

private fun unquoteRootScalar(value: String): String {
    val trimmed = value.trim()
    return when {
        trimmed.length >= 2 &&
            trimmed.first() == '"' &&
            trimmed.last() == '"' -> trimmed.substring(1, trimmed.length - 1)
        trimmed.length >= 2 &&
            trimmed.first() == '\'' &&
            trimmed.last() == '\'' -> trimmed.substring(1, trimmed.length - 1)
        else -> trimmed
    }
}

private val ROOT_EXTERNAL_CONTROLLER =
    Regex("(?m)^external-controller:\\s*([^\\r\\n#]+?)\\s*$")
private val ROOT_CONTROLLER_SECRET = Regex("(?m)^secret:\\s*([^\\r\\n#]+?)\\s*$")
