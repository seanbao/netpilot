package app.netpilot.android

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.fail
import org.junit.Test

class AndroidUnsupportedPlatformFeaturesTest {
    @Test
    fun platformShellIsDisabled() {
        assertFalse(AndroidUnsupportedPlatformFeatures.usePlatformShell())
    }

    @Test
    fun sshAgentReportsStableUnsupportedMessage() {
        assertUnsupported(AndroidUnsupportedPlatformFeatures.SSH_AGENT_MESSAGE) {
            AndroidUnsupportedPlatformFeatures.connectSSHAgent()
        }
    }

    @Test
    fun platformShellReportsStableUnsupportedMessage() {
        assertUnsupported(AndroidUnsupportedPlatformFeatures.PLATFORM_SHELL_MESSAGE) {
            AndroidUnsupportedPlatformFeatures.checkPlatformShell()
        }
        assertUnsupported(AndroidUnsupportedPlatformFeatures.PLATFORM_SHELL_MESSAGE) {
            AndroidUnsupportedPlatformFeatures.openShellSession()
        }
    }

    @Test
    fun userLookupReportsStableUnsupportedMessage() {
        assertUnsupported(AndroidUnsupportedPlatformFeatures.USER_LOOKUP_MESSAGE) {
            AndroidUnsupportedPlatformFeatures.lookupUser()
        }
    }

    @Test
    fun sftpServerReportsStableUnsupportedMessage() {
        assertUnsupported(AndroidUnsupportedPlatformFeatures.SFTP_SERVER_MESSAGE) {
            AndroidUnsupportedPlatformFeatures.lookupSFTPServer()
        }
    }

    @Test
    fun systemSshHostKeyReportsStableUnsupportedMessage() {
        assertUnsupported(AndroidUnsupportedPlatformFeatures.SYSTEM_SSH_HOST_KEY_MESSAGE) {
            AndroidUnsupportedPlatformFeatures.readSystemSSHHostKey()
        }
    }

    private fun assertUnsupported(expectedMessage: String, action: () -> Unit) {
        try {
            action()
            fail("expected unsupported platform feature")
        } catch (error: UnsupportedOperationException) {
            assertEquals(expectedMessage, error.message)
        }
    }
}
