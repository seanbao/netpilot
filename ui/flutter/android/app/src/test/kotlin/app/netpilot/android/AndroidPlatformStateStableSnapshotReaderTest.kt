package app.netpilot.android

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertSame
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

class AndroidPlatformStateStableSnapshotReaderTest {
    @Test
    fun structuralFailureRetriesOnlyWhenTrailingVersionProvesACommit() {
        val first = version(1)
        val second = version(2)
        val versions = ArrayDeque(listOf(first, second, second, second))
        var rowReads = 0

        val rows = AndroidPlatformStateStableSnapshotReader.read(
            maxAttempts = 3,
            readVersion = { versions.removeFirst() },
            readRows = {
                rowReads += 1
                if (rowReads == 1) throw AndroidPlatformStateStoreCorruptException("mixed rows")
                SnapshotRows(second)
            },
            rowsVersion = SnapshotRows::version,
            structuralFailure = AndroidPlatformStateSnapshotFailurePolicy::isStructural,
        )

        assertEquals(SnapshotRows(second), rows)
        assertEquals(2, rowReads)
        assertTrue(versions.isEmpty())
    }

    @Test
    fun structuralFailureAtOneStableVersionRemainsFailClosed() {
        val stable = version(7)
        val failure = AndroidPlatformStateStoreCorruptException("durably bad rows")
        var rowReads = 0

        val thrown = assertThrows(AndroidPlatformStateStoreCorruptException::class.java) {
            AndroidPlatformStateStableSnapshotReader.read(
                maxAttempts = 8,
                readVersion = { stable },
                readRows = {
                    rowReads += 1
                    throw failure
                },
                rowsVersion = SnapshotRows::version,
                structuralFailure = AndroidPlatformStateSnapshotFailurePolicy::isStructural,
            )
        }

        assertSame(failure, thrown)
        assertEquals(1, rowReads)
    }

    @Test
    fun stableRowVersionMismatchIsDurableCorruption() {
        val stable = version(4)
        val thrown = assertThrows(AndroidPlatformStateStoreCorruptException::class.java) {
            AndroidPlatformStateStableSnapshotReader.read(
                maxAttempts = 8,
                readVersion = { stable },
                readRows = { SnapshotRows(version(3)) },
                rowsVersion = SnapshotRows::version,
                structuralFailure = AndroidPlatformStateSnapshotFailurePolicy::isStructural,
            )
        }

        assertTrue(thrown.message.orEmpty().contains("stable rows"))
    }

    @Test
    fun nonStructuralFailureIsNeverRetriedOrReclassified() {
        val failure = AndroidPlatformStateStoreValidationException("not a row snapshot race")
        var versionReads = 0
        val thrown = assertThrows(AndroidPlatformStateStoreValidationException::class.java) {
            AndroidPlatformStateStableSnapshotReader.read(
                maxAttempts = 8,
                readVersion = {
                    versionReads += 1
                    version(1)
                },
                readRows = { throw failure },
                rowsVersion = SnapshotRows::version,
                structuralFailure = AndroidPlatformStateSnapshotFailurePolicy::isStructural,
            )
        }

        assertSame(failure, thrown)
        assertEquals(1, versionReads)
        assertFalse(AndroidPlatformStateSnapshotFailurePolicy.isStructural(failure))
    }

    @Test
    fun stableSnapshotMarkerIsPromotedToDurableCorruption() {
        val stable = version(9)
        val marker = AndroidPlatformStateSqliteSnapshotChangedException()
        val thrown = assertThrows(AndroidPlatformStateStoreCorruptException::class.java) {
            AndroidPlatformStateStableSnapshotReader.read(
                maxAttempts = 8,
                readVersion = { stable },
                readRows = { throw marker },
                rowsVersion = SnapshotRows::version,
                structuralFailure = AndroidPlatformStateSnapshotFailurePolicy::isStructural,
            )
        }

        assertSame(marker, thrown.cause)
    }

    private fun version(generation: Long) = AndroidHostStateVersion(LINEAGE, generation)

    private data class SnapshotRows(val version: AndroidHostStateVersion)

    private companion object {
        const val LINEAGE = "h1:0123456789abcdef0123456789abcdef"
    }
}
