package app.netpilot.android

/** Exact request-code ownership shared by permission admission, persistence, and callbacks. */
internal object AndroidHostVpnPermissionPolicy {
    const val FIRST_REQUEST_CODE = 0x5000
    const val LAST_REQUEST_CODE = 0x7fff

    fun manages(requestCode: Int): Boolean = requestCode in FIRST_REQUEST_CODE..LAST_REQUEST_CODE
}
