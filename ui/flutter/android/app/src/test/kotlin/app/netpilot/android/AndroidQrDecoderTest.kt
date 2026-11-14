package app.netpilot.android

import java.security.MessageDigest
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Test
import kotlin.math.abs
import kotlin.math.ceil
import kotlin.math.cos
import kotlin.math.floor
import kotlin.math.sin
import kotlin.random.Random

class AndroidQrDecoderTest {
    @Test
    fun `large subscription codes through version twenty decode in normal and inverted polarity`() {
        val large = listOf(
            Layout(0, 24, group(5, 41) + group(5, 42), listOf(6, 26, 48, 70)),
            Layout(0, 28, group(7, 45) + group(3, 46), listOf(6, 26, 50, 74)),
            Layout(0, 28, group(10, 46) + listOf(47), listOf(6, 30, 54, 78)),
            Layout(0, 26, group(9, 43) + group(4, 44), listOf(6, 30, 56, 82)),
            Layout(0, 26, group(3, 44) + group(11, 45), listOf(6, 30, 58, 86)),
            Layout(0, 26, group(3, 41) + group(13, 42), listOf(6, 34, 62, 90)),
        )
        for ((i, layout) in large.withIndex()) {
            val version = i + 15
            val url = "https://example.com/feed?key=".padEnd(layout.blocks.sum() - 3, 'x')
            val qr = Encoder(version, layout, mask = if (version == 20) 0 else i, segments = listOf(Segment(4, url)))
            if (version == 20) {
                // Same row-major module digest and payload as netpilot_qr_code_test.dart.
                val modules = qr.bitmap(1, margin = 0).luma.map { if (it.toInt() == 18) 1.toByte() else 0.toByte() }.toByteArray()
                val digest = MessageDigest.getInstance("SHA-256").digest(modules).joinToString("") { "%02x".format(it) }
                assertEquals("c337a12722f6c4e61ac02af973e09875abfed0ab1be15310577855080297d56c", digest)
            }
            val normal = qr.bitmap(4)
            assertExact(url, normal, "version $version")
            if (version == 15 || version == 20) {
                val inverted = ByteArray(normal.luma.size) { normal.luma[it].toInt().inv().toByte() }
                assertExact(url, Raster(normal.side, inverted), "inverted version $version")
            }
        }
    }

    @Test
    fun `versions one through fourteen decode exact subscription bytes under rotation and noise`() {
        for ((offset, layout) in layouts.withIndex()) {
            val version = offset + 1
            // A version 1-L symbol has room for only 17 byte-mode characters.
            val url = when (version) {
                1 -> "https://a.co/x"
                2, 3 -> SUBSCRIPTION
                else -> INSTALL_LINK
            }
            val qr = Encoder(version, layout, mask = offset % 8, segments = listOf(Segment(4, url)))
            assertExact(url, qr.bitmap(6, margin = 4), "version $version")
            val angle = listOf(90.0, -27.0, 180.0, 44.0, 7.0)[offset % 5]
            assertExact(url, qr.bitmap(7, margin = offset % 4, degrees = angle, noise = true),
                "rotated version $version")
        }
    }

    @Test
    fun `M level versions one through six across every mask damage perspective and reflection`() {
        val capacities = listOf(14, 26, 42, 62, 84, 106)
        val parity = listOf(10, 16, 26, 18, 24, 16)
        val blocks = listOf(1, 1, 1, 2, 2, 4)
        for ((i, capacity) in capacities.withIndex()) for (mask in 0..7) {
            val version = i + 1
            val url = "https://a.co/".padEnd(capacity, ('a'.code + mask).toChar())
            val layout = Layout(0, parity[i], group(blocks[i], (capacity + 2) / blocks[i]), layouts[i].align)
            val qr = Encoder(version, layout, mask, listOf(Segment(4, url)))
            for (damaged in listOf(false, true)) {
                if (damaged) for (index in listOf(0, 17, 34)) qr.flip(qr.dataCells[index])
                for (tilt in listOf(0.0, 0.08, 0.15)) for (mirror in listOf(false, true)) {
                    assertExact(url, qr.bitmap(6, topInset = tilt, mirror = mirror),
                        "version=$version mask=$mask damaged=$damaged tilt=$tilt mirror=$mirror")
                }
            }
        }
    }

    @Test
    fun `mixed segments with damaged format and symbol blocks are corrected`() {
        val segments = listOf(Segment(2, "HTTPS://EXAMPLE.COM/"), Segment(1, "001234567"), Segment(4, ".yaml"))
        val qr = Encoder(10, layouts[9], mask = 7, segments = segments)
        for (word in 0 until 19) qr.flip(qr.dataCells[word * 8])
        for (index in listOf(0, 3, 8)) {
            qr.flip(qr.formatA[index])
            qr.flip(qr.formatB[index])
        }
        for (index in listOf(1, 9, 17)) {
            qr.flip(qr.versionA[index])
            qr.flip(qr.versionB[index])
        }
        assertExact(segments.joinToString("") { it.text }, qr.bitmap(8, degrees = -12.0, noise = true),
            "damaged mixed-mode QR")
    }

    @Test
    fun `uneven light and moderate perspective retain the subscription text`() {
        val qr = Encoder(8, layouts[7], mask = 4, segments = listOf(Segment(4, INSTALL_LINK)))
        assertExact(INSTALL_LINK, qr.bitmap(7, margin = 5, degrees = 14.0, lighting = true),
            "uneven lighting")
        assertExact(INSTALL_LINK, qr.bitmap(10, margin = 5, degrees = 12.0, perspective = 0.075),
            "perspective")
    }

    @Test
    fun `malformed grids and uncorrectable payloads are rejected`() {
        assertNull(AndroidQrDecoder.decode(70, 70, ByteArray(70 * 70) { 80 }))
        assertNull(AndroidQrDecoder.decode(70, 70, ByteArray(503)))
        assertNull(AndroidQrDecoder.decode(100, 100, Random(430).nextBytes(100 * 100)))
        val qr = Encoder(1, layouts[0], mask = 0, segments = listOf(Segment(4, "https://a.co/x")))
        for (word in 0 until 9) qr.flip(qr.dataCells[word * 8])
        val bitmap = qr.bitmap(7)
        assertNull(AndroidQrDecoder.decode(bitmap.side, bitmap.side, bitmap.luma))
    }

    @Test
    fun `only subscription prefill fields pass Android launch handoff validation`() {
        fun subscription(text: String) = AndroidLaunchHandoffParser.scannedSubscription(text) as AndroidLaunchHandoff.Subscription
        val direct = subscription(SUBSCRIPTION)
        assertEquals(SUBSCRIPTION, direct.url)
        assertNull(direct.name)
        assertEquals("http://example.com/sub.yaml",
            subscription("http://example.com/sub.yaml").url)
        for (scheme in listOf("clash", "netpilot")) {
            val handoff = subscription(
                "$scheme://install-config?url=https%3A%2F%2Fexample.com%2Fsub.yaml&name=Aero%20Grid",
            )
            assertEquals(SUBSCRIPTION, handoff.url)
            assertEquals("Aero Grid", handoff.name)
        }
        for (text in listOf(
            "file:///sub.yaml", "https://name@example.com/sub.yaml", "https://example.com/sub.yaml#fragment",
            "https://example.com:0/sub.yaml", "https://example.com/sub\n.yaml", "clash://install-config?url=file%3A%2F%2F%2Fabc",
            "netpilot://install-config?url=https://example.com/a&url=https://example.com/b",
            "netpilot://other?url=https://example.com/sub.yaml",
        )) assertEquals(AndroidQrScanResult.Hint.InvalidLink, AndroidLaunchHandoffParser.scannedSubscription(text))
    }

    @Test
    fun `plain LAN proxy endpoints get Wi-Fi instructions on either scan path`() {
        for (url in listOf("http://192.168.1.4:7890", "http://10.1.2.3:1/", "http://172.31.255.254:65535")) {
            assertEquals(AndroidQrScanResult.Hint.LanProxy, AndroidLaunchHandoffParser.scannedSubscription(url))
        }
        for (url in listOf("https://192.168.1.4:7890", "http://192.168.1.4:7890/sub",
            "http://192.168.1.4:7890/?feed=1", "http://172.32.1.4:7890")) {
            assertEquals(url, (AndroidLaunchHandoffParser.scannedSubscription(url) as AndroidLaunchHandoff.Subscription).url)
        }
    }

    private fun assertExact(expected: String, bitmap: Raster, label: String) {
        val decoded = AndroidQrDecoder.decode(bitmap.side, bitmap.side, bitmap.luma)
        assertNotNull(label, decoded)
        assertArrayEquals(label, expected.toByteArray(), decoded!!.toByteArray())
    }

    private data class Segment(val mode: Int, val text: String)
    private data class Layout(val levelBits: Int, val parity: Int, val blocks: List<Int>, val align: List<Int>)
    private data class Raster(val side: Int, val luma: ByteArray)

    // Small fixture encoder using polynomial division, explicit data-block lengths, and rasterized pixels.
    private class Encoder(private val version: Int, layout: Layout, mask: Int, segments: List<Segment>) {
        private val side = 17 + 4 * version
        private val modules = Array(side) { BooleanArray(side) }
        private val function = Array(side) { BooleanArray(side) }
        val dataCells = mutableListOf<Pair<Int, Int>>()
        val formatA = (0..5).map { 8 to it } + listOf(8 to 7, 8 to 8, 7 to 8) + (5 downTo 0).map { it to 8 }
        val formatB = (side - 1 downTo side - 8).map { it to 8 } + (side - 7 until side).map { 8 to it }
        val versionA = (0 until 18).map { side - 11 + it % 3 to it / 3 }
        val versionB = versionA.map { (x, y) -> y to x }

        init {
            for (i in 0 until side) {
                mark(i, 6, i % 2 == 0)
                mark(6, i, i % 2 == 0)
            }
            finder(3, 3)
            finder(side - 4, 3)
            finder(3, side - 4)
            for (y in layout.align) for (x in layout.align) {
                val corners = listOf(6 to 6, 6 to side - 7, side - 7 to 6)
                if ((x to y) !in corners) {
                    for (dy in -2..2) for (dx in -2..2) {
                        mark(x + dx, y + dy, maxOf(abs(dx), abs(dy)) != 1)
                    }
                }
            }
            val format = bch(layout.levelBits * 8 + mask, 10, 0x537) xor 0x5412
            placeBits(formatA, format)
            placeBits(formatB, format)
            mark(8, side - 8, true)
            if (version >= 7) {
                val code = bch(version, 12, 0x1f25)
                placeBits(versionA, code)
                placeBits(versionB, code)
            }
            val data = encodeSegments(layout.blocks.sum(), segments)
            var start = 0
            val blocks = layout.blocks.map { length ->
                data.sliceArray(start until start + length).also { start += length }
            }
            val parity = blocks.map { encodeParity(it, layout.parity) }
            val encoded = mutableListOf<Int>()
            for (i in 0 until layout.blocks.max()) for (block in blocks) {
                if (i < block.size) encoded.add(block[i])
            }
            for (i in 0 until layout.parity) for (block in parity) encoded.add(block[i])
            var right = side - 1
            var upwards = true
            while (right > 0) {
                if (right == 6) right--
                for (index in 0 until side) {
                    val y = if (upwards) side - 1 - index else index
                    for (x in right downTo right - 1) {
                        if (function[y][x]) continue
                        val indexInStream = dataCells.size
                        val dataByte = encoded.getOrElse(indexInStream / 8) { 0 }
                        val bit = dataByte shr (7 - indexInStream % 8) and 1
                        modules[y][x] = (bit != 0) xor maskBit(mask, x, y)
                        dataCells.add(x to y)
                    }
                }
                right -= 2
                upwards = !upwards
            }
            assertEquals("fixture block layout for version $version", encoded.size, dataCells.size / 8)
        }

        fun flip(cell: Pair<Int, Int>) {
            val (x, y) = cell
            modules[y][x] = !modules[y][x]
        }

        private fun placeBits(positions: List<Pair<Int, Int>>, code: Int) {
            positions.forEachIndexed { i, (x, y) -> mark(x, y, code and (1 shl i) != 0) }
        }

        private fun finder(cx: Int, cy: Int) {
            for (dy in -4..4) for (dx in -4..4) {
                val radius = maxOf(abs(dx), abs(dy))
                mark(cx + dx, cy + dy, radius != 2 && radius != 4)
            }
        }

        private fun mark(x: Int, y: Int, black: Boolean) {
            if (x !in 0 until side || y !in 0 until side) return
            modules[y][x] = black
            function[y][x] = true
        }

        private fun encodeSegments(capacity: Int, segments: List<Segment>): IntArray {
            val bits = mutableListOf<Int>()
            fun append(value: Int, width: Int) {
                for (i in width - 1 downTo 0) bits.add(value shr i and 1)
            }
            for ((mode, text) in segments) {
                append(mode, 4)
                val baseWidth = when (mode) { 1 -> 10; 2 -> 9; else -> 8 }
                append(text.length, baseWidth + if (version < 10) 0 else if (mode == 4) 8 else 2)
                when (mode) {
                    1 -> text.chunked(3).forEach { append(it.toInt(), 3 * it.length + 1) }
                    2 -> text.chunked(2).forEach {
                        val first = ALPHA.indexOf(it[0])
                        if (it.length == 1) append(first, 6) else append(first * 45 + ALPHA.indexOf(it[1]), 11)
                    }
                    4 -> text.toByteArray().forEach { append(it.toInt(), 8) }
                    else -> error("unexpected fixture mode")
                }
            }
            require(bits.size <= capacity * 8)
            append(0, minOf(4, capacity * 8 - bits.size))
            append(0, (8 - bits.size % 8) % 8)
            var filler = 0
            while (bits.size < capacity * 8) append(if (filler++ % 2 == 0) 236 else 17, 8)
            return bits.chunked(8).map { octet -> octet.fold(0) { value, bit -> 2 * value + bit } }.toIntArray()
        }

        fun bitmap(
            scale: Int, margin: Int = 4, degrees: Double = 0.0, noise: Boolean = false,
            lighting: Boolean = false, perspective: Double = 0.0, topInset: Double = 0.0, mirror: Boolean = false,
        ): Raster {
            val angle = Math.toRadians(degrees)
            val cosine = cos(angle)
            val sine = sin(angle)
            val extent = ceil((side + 2 * margin) * scale * (abs(sine) + abs(cosine))).toInt()
            val random = Random(1732 + version)
            val bitmap = ByteArray(extent * extent) { index ->
                val x = (index % extent + 0.5 - extent / 2.0) / scale
                val y = (index / extent + 0.5 - extent / 2.0) / scale
                val imageX = if (mirror) -x else x
                val rx = imageX * cosine + y * sine
                val ry = y * cosine - imageX * sine
                // Inverse projection of a trapezoid with each upper corner inset by topInset * side.
                val heightFraction = ry / side + 0.5
                val widthFraction = 1 - 2 * topInset * (1 - heightFraction)
                val depth = (1 - perspective * ry / side) * widthFraction
                val sourceX = floor(rx / depth + side / 2.0).toInt()
                val sourceY = if (topInset == 0.0) floor(ry / depth + side / 2.0).toInt()
                    else floor(side * heightFraction / widthFraction).toInt()
                val black = sourceX in 0 until side && sourceY in 0 until side && modules[sourceY][sourceX]
                val shading = if (lighting) 165 * (index % extent) / extent else 0
                val base = if (lighting) (if (black) 8 else 88) + shading else if (black) 18 else 235
                val pixel = if (!noise) base else if (random.nextInt(200) == 0) 255 - base else base + random.nextInt(-8, 9)
                pixel.coerceIn(0, 255).toByte()
            }
            return Raster(extent, bitmap)
        }
    }

    private companion object {
        private const val SUBSCRIPTION = "https://example.com/sub.yaml"
        private const val INSTALL_LINK = "clash://install-config?url=https://example.com/sub.yaml"
        private const val ALPHA = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ $%*+-./:"

        private fun group(n: Int, data: Int) = List(n) { data }
        private val layouts = listOf(
            Layout(1, 7, listOf(19), emptyList()),
            Layout(1, 10, listOf(34), listOf(6, 18)),
            Layout(3, 18, group(2, 17), listOf(6, 22)),
            Layout(0, 18, group(2, 32), listOf(6, 26)),
            Layout(3, 18, group(2, 15) + group(2, 16), listOf(6, 30)),
            Layout(0, 16, group(4, 27), listOf(6, 34)),
            Layout(2, 26, group(4, 13) + listOf(14), listOf(6, 22, 38)),
            Layout(3, 22, group(4, 18) + group(2, 19), listOf(6, 24, 42)),
            Layout(0, 22, group(3, 36) + group(2, 37), listOf(6, 26, 46)),
            Layout(2, 28, group(6, 15) + group(2, 16), listOf(6, 28, 50)),
            Layout(1, 20, group(4, 81), listOf(6, 30, 54)),
            Layout(3, 26, group(4, 20) + group(6, 21), listOf(6, 32, 58)),
            Layout(0, 22, group(8, 37) + listOf(38), listOf(6, 34, 62)),
            Layout(2, 24, group(11, 12) + group(5, 13), listOf(6, 26, 46, 66)),
        )

        private fun bch(data: Int, bits: Int, divisor: Int): Int {
            var remainder = data
            repeat(bits) {
                remainder = remainder shl 1
                if (remainder shr bits != 0) remainder = remainder xor divisor
            }
            return (data shl bits) xor remainder
        }

        private fun maskBit(mask: Int, x: Int, y: Int): Boolean = when (mask) {
            0 -> (y + x) % 2 == 0
            1 -> y and 1 == 0
            2 -> x % 3 == 0
            3 -> (y + x) % 3 == 0
            4 -> (y / 2 + x / 3) and 1 == 0
            5 -> (y * x) % 6 == 0
            6 -> ((y * x) % 2 + (y * x) % 3) and 1 == 0
            else -> ((x + y) + (y * x) % 3) and 1 == 0
        }

        private fun multiply(a: Int, b: Int): Int {
            var terms = a
            var result = 0
            for (bit in 0 until 8) {
                if (b shr bit and 1 != 0) result = result xor terms
                terms = terms shl 1
                if (terms shr 8 != 0) terms = terms xor 0x11d
            }
            return result
        }

        private fun encodeParity(data: IntArray, size: Int): IntArray {
            var generator = intArrayOf(1)
            var root = 1
            repeat(size) {
                val next = IntArray(generator.size + 1)
                for ((i, coefficient) in generator.withIndex()) {
                    next[i] = next[i] xor coefficient
                    next[i + 1] = next[i + 1] xor multiply(coefficient, root)
                }
                generator = next
                root = multiply(root, 2)
            }
            val remainder = data.copyOf(data.size + size)
            for (i in data.indices) {
                val leading = remainder[i]
                for ((j, term) in generator.withIndex()) remainder[i + j] = remainder[i + j] xor multiply(term, leading)
            }
            return remainder.copyOfRange(data.size, remainder.size)
        }
    }
}
