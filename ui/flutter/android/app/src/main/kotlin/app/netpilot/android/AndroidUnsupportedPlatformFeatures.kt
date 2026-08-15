package app.netpilot.android

internal object AndroidUnsupportedPlatformFeatures {
    const val SSH_AGENT_MESSAGE = "SSH agent is not supported"
    const val PLATFORM_SHELL_MESSAGE = "platform shell is not supported"
    const val USER_LOOKUP_MESSAGE = "user lookup is not supported"
    const val SFTP_SERVER_MESSAGE = "SFTP server is not supported"
    const val SYSTEM_SSH_HOST_KEY_MESSAGE = "system SSH host key is not supported"

    fun connectSSHAgent(): Int {
        throw unsupported(SSH_AGENT_MESSAGE)
    }

    fun usePlatformShell(): Boolean = false

    fun checkPlatformShell() {
        throw unsupported(PLATFORM_SHELL_MESSAGE)
    }

    fun openShellSession(): Nothing {
        throw unsupported(PLATFORM_SHELL_MESSAGE)
    }

    fun lookupUser(): Nothing {
        throw unsupported(USER_LOOKUP_MESSAGE)
    }

    fun lookupSFTPServer(): String {
        throw unsupported(SFTP_SERVER_MESSAGE)
    }

    fun readSystemSSHHostKey(): String {
        throw unsupported(SYSTEM_SSH_HOST_KEY_MESSAGE)
    }

    private fun unsupported(message: String): UnsupportedOperationException {
        return UnsupportedOperationException(message)
    }
}
