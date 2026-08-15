package app.netpilot.android

/** Allocation-bounded lowercase hexadecimal encoding for cryptographic digests. */
internal fun ByteArray.toLowercaseHex(): String {
    val output = CharArray(size * 2)
    forEachIndexed { index, byte ->
        val value = byte.toInt() and 0xff
        output[index * 2] = LOWERCASE_HEX[value ushr 4]
        output[index * 2 + 1] = LOWERCASE_HEX[value and 0x0f]
    }
    return output.concatToString()
}

private const val LOWERCASE_HEX = "0123456789abcdef"
