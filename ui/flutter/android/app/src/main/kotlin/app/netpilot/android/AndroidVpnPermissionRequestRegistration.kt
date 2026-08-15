package app.netpilot.android

/** Durable correlation between one Android permission request and its Host session owner. */
internal data class AndroidVpnPermissionRequestRegistration(
    val requestCode: Int,
    val ref: AndroidTunnelSessionRef,
    /** null while the external Activity owns the request; non-null while durable commit is due. */
    val resultGranted: Boolean? = null,
    val requestedAt: Long = System.currentTimeMillis(),
)
