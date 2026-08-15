package app.netpilot.android

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

class AndroidRuntimeDestinationEndpointParserTest {
    @Test
    fun `strict parser accepts canonical host and bracketed IPv6 endpoints`() {
        assertEquals(
            AndroidRuntimeDestinationEndpoint("203.0.113.7", 443),
            AndroidRuntimeDestinationEndpointParser.parse("203.0.113.7:443"),
        )
        assertEquals(
            AndroidRuntimeDestinationEndpoint("2001:db8::7", 8443),
            AndroidRuntimeDestinationEndpointParser.parse("[2001:db8::7]:8443"),
        )
    }

    @Test
    fun `strict parser rejects missing ambiguous or invalid ports`() {
        listOf(
            "",
            "example.com",
            "example.com:",
            ":443",
            "2001:db8::7:443",
            "[2001:db8::7]443",
            "[2001:db8::7]:",
            "[2001:db8::7]:0",
            "example.com:65536",
            "example.com:+443",
            "https://example.com:443",
            "example.com:443/path",
        ).forEach { destination ->
            assertNull(destination, AndroidRuntimeDestinationEndpointParser.parse(destination))
        }
    }
}
