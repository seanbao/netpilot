package app.netpilot.android

import android.os.Build
import org.junit.Assert.assertEquals
import org.junit.Assert.fail
import org.junit.Test

class AndroidConnectionOwnerResolverTest {
    @Test
    fun rejectsUnsupportedAndroidVersionsWithoutCallingProvider() {
        val provider = FakeConnectionOwnerProvider(uid = 1234)

        try {
            AndroidConnectionOwnerResolver.resolve(
                query = query(),
                sdkInt = Build.VERSION_CODES.N,
                invalidUid = -1,
                provider = provider,
            )
            fail("expected unsupported Android version")
        } catch (error: IllegalStateException) {
            assertEquals("connection owner lookup requires Android 10+", error.message)
        }

        assertEquals(emptyList<AndroidConnectionOwnerQuery>(), provider.queries)
    }

    @Test
    fun invalidUidIsReportedAsMissingOwner() {
        val provider = FakeConnectionOwnerProvider(uid = -1)

        try {
            AndroidConnectionOwnerResolver.resolve(
                query = query(),
                sdkInt = 29,
                invalidUid = -1,
                provider = provider,
            )
            fail("expected missing owner")
        } catch (error: IllegalStateException) {
            assertEquals("connection owner not found", error.message)
        }

        assertEquals(1, provider.queries.size)
        assertEquals(emptyList<Int>(), provider.packageLookups)
    }

    @Test
    fun sharedUidDoesNotSelectAnArbitraryPackage() {
        val request = query(
            ipProtocol = 6,
            sourceAddress = "10.0.0.2",
            sourcePort = 41820,
            destinationAddress = "93.184.216.34",
            destinationPort = 443,
        )
        val provider = FakeConnectionOwnerProvider(
            uid = 3210,
            packages = listOf("com.example.browser", "com.example.webview"),
        )

        val result = AndroidConnectionOwnerResolver.resolve(
            query = request,
            sdkInt = 35,
            invalidUid = -1,
            provider = provider,
        )

        assertEquals(3210, result.uid)
        assertEquals("", result.userName)
        assertEquals(listOf("com.example.browser", "com.example.webview"), result.packageNames)
        assertEquals(listOf(request), provider.queries)
        assertEquals(listOf(3210), provider.packageLookups)
    }

    @Test
    fun resolvedUidRetainsOneVerifiablePackage() {
        val provider = FakeConnectionOwnerProvider(uid = 3210, packages = listOf("com.example.browser"))
        val result = AndroidConnectionOwnerResolver.resolve(query(), sdkInt = 35, provider = provider)
        assertEquals(3210, result.uid)
        assertEquals("com.example.browser", result.userName)
    }

    @Test
    fun emptyPackageListKeepsUidAndBlankUserName() {
        val provider = FakeConnectionOwnerProvider(uid = 3210, packages = emptyList())

        val result = AndroidConnectionOwnerResolver.resolve(
            query = query(),
            sdkInt = 35,
            invalidUid = -1,
            provider = provider,
        )

        assertEquals(3210, result.uid)
        assertEquals("", result.userName)
        assertEquals(emptyList<String>(), result.packageNames)
    }

    private fun query(
        ipProtocol: Int = 17,
        sourceAddress: String = "192.0.2.10",
        sourcePort: Int = 12345,
        destinationAddress: String = "198.51.100.20",
        destinationPort: Int = 53,
    ) = AndroidConnectionOwnerQuery(
        ipProtocol = ipProtocol,
        sourceAddress = sourceAddress,
        sourcePort = sourcePort,
        destinationAddress = destinationAddress,
        destinationPort = destinationPort,
    )
}

private class FakeConnectionOwnerProvider(
    private val uid: Int,
    private val packages: List<String> = emptyList(),
) : AndroidConnectionOwnerProvider {
    val queries = mutableListOf<AndroidConnectionOwnerQuery>()
    val packageLookups = mutableListOf<Int>()

    override fun lookupUid(query: AndroidConnectionOwnerQuery): Int {
        queries += query
        return uid
    }

    override fun packageNamesForUid(uid: Int): List<String> {
        packageLookups += uid
        return packages
    }
}
