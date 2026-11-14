package app.netpilot.android

import java.nio.ByteBuffer
import java.nio.charset.CharacterCodingException
import kotlin.math.abs
import kotlin.math.hypot
import kotlin.math.roundToInt
import kotlin.math.sqrt

/** QR Model 2, versions 1–20, with numeric, alphanumeric and byte segments. */
internal object AndroidQrDecoder {
    const val MAX_SIDE = 1_536
    private const val MAX_VERSION = 20

    fun decode(width: Int, height: Int, luminance: ByteArray): String? {
        if (width !in 21..MAX_SIDE || height !in 21..MAX_SIDE || luminance.size != width * height) return null
        val threshold = globalThreshold(luminance) ?: return null
        return decodePolarity(width, height, luminance, threshold)
            ?: decodePolarity(width, height, ByteArray(luminance.size) { luminance[it].toInt().inv().toByte() }, 255 - threshold)
    }

    private fun decodePolarity(width: Int, height: Int, luminance: ByteArray, threshold: Int): String? {
        for (adaptive in listOf(false, true)) {
            val image = QrImage.binarize(width, height, luminance, threshold, adaptive)
            for (triangle in finderTriangles(image)) {
                val estimated = ((triangle.dimension - 17) / 4).roundToInt()
                val sizes = (1..MAX_VERSION).sortedBy { abs(it - estimated) }.take(5)
                // Perspective can distort the timing lines even when all three finders are correct.
                val candidates = sizes.map { version ->
                    val grid = QrGrid(triangle, 17 + 4 * version)
                    grid to grid.patternErrors(image)
                }.sortedBy { it.second }
                val (g, h) = triangle.finderPerspective(image)
                for ((affine, errors) in candidates) {
                    val corners = QrGrid(triangle, affine.size, g, h)
                    val grids = when {
                        g == 0.0 && h == 0.0 -> listOf(affine)
                        corners.patternErrors(image) < errors -> listOf(corners, affine)
                        else -> listOf(affine, corners)
                    }
                    for (grid in grids) grid.decode(image)?.let { return it }
                    if (affine.size > 21) {
                        for (grid in grids) {
                            for (refined in grid.align(image)) refined.decode(image)?.let { return it }
                        }
                    } else {
                        // Version 1 has no alignment mark. Refine the inferred far corner within
                        // the raster uncertainty of the finder edges.
                        for (dg in listOf(-0.04, 0.0, 0.04)) for (dh in listOf(-0.04, 0.0, 0.04)) {
                            if (dg != 0.0 || dh != 0.0) {
                                QrGrid(triangle, 21, g + dg, h + dh).decode(image)?.let { return it }
                            }
                        }
                    }
                }
            }
        }
        return null
    }

    private fun globalThreshold(pixels: ByteArray): Int? {
        val histogram = IntArray(256)
        for (pixel in pixels) histogram[pixel.toInt() and 255]++
        if (histogram.indexOfLast { it > 0 } - histogram.indexOfFirst { it > 0 } < 24) return null
        val sum = histogram.indices.sumOf { it.toDouble() * histogram[it] }
        var below = 0
        var belowSum = 0.0
        var best = -1.0
        var first = 0
        var last = 0
        for (value in 0..254) {
            below += histogram[value]
            belowSum += value.toDouble() * histogram[value]
            val above = pixels.size - below
            if (below == 0 || above == 0) continue
            val difference = belowSum / below - (sum - belowSum) / above
            val score = below.toDouble() * above * difference * difference
            if (score > best) {
                best = score
                first = value
                last = value
            } else if (score == best && value == last + 1) {
                last = value
            }
        }
        return (first + last) / 2
    }

    private class QrImage(val width: Int, val height: Int, private val black: BooleanArray) {
        fun dark(x: Int, y: Int): Boolean = x in 0 until width && y in 0 until height && black[y * width + x]
        fun dark(x: Double, y: Double): Boolean = dark(x.roundToInt(), y.roundToInt())

        companion object {
            fun binarize(
                width: Int, height: Int, pixels: ByteArray, global: Int, adaptive: Boolean,
            ): QrImage {
                fun gray(i: Int) = pixels[i].toInt() and 255
                if (!adaptive) return QrImage(width, height, BooleanArray(pixels.size) { gray(it) <= global })
                val tile = (minOf(width, height) / 24).coerceIn(8, 32)
                val columns = (width + tile - 1) / tile
                val rows = (height + tile - 1) / tile
                val low = IntArray(rows * columns) { 255 }
                val high = IntArray(low.size)
                for (y in 0 until height) for (x in 0 until width) {
                    val i = y / tile * columns + x / tile
                    val value = gray(y * width + x)
                    low[i] = minOf(low[i], value)
                    high[i] = maxOf(high[i], value)
                }
                val thresholds = IntArray(low.size)
                for (y in 0 until rows) for (x in 0 until columns) {
                    var minimum = 255
                    var maximum = 0
                    for (ty in maxOf(0, y - 1)..minOf(rows - 1, y + 1)) {
                        for (tx in maxOf(0, x - 1)..minOf(columns - 1, x + 1)) {
                            minimum = minOf(minimum, low[ty * columns + tx])
                            maximum = maxOf(maximum, high[ty * columns + tx])
                        }
                    }
                    thresholds[y * columns + x] = if (maximum - minimum >= 36) {
                        (minimum + maximum) / 2
                    } else global
                }
                return QrImage(width, height, BooleanArray(pixels.size) { i ->
                    gray(i) <= thresholds[(i / width) / tile * columns + (i % width) / tile]
                })
            }
        }
    }

    private data class Finder(var x: Double, var y: Double, var pitch: Double, var hits: Int = 1) {
        fun combine(other: Finder) {
            hits++
            x += (other.x - x) / hits
            y += (other.y - y) / hits
            pitch += (other.pitch - pitch) / hits
        }
    }

    private fun finderPitch(runs: IntArray): Double? {
        val pitch = runs.sum() / 7.0
        if (pitch < 1 || runs.any { it == 0 }) return null
        for (i in runs.indices) {
            val modules = if (i == 2) 3 else 1
            if (abs(runs[i] - modules * pitch) > pitch * if (i == 2) 1.5 else 0.78) return null
        }
        return pitch
    }

    private data class Cross(val center: Double, val pitch: Double)

    private fun refineCross(
        image: QrImage, fixed: Int, center: Int, vertical: Boolean, pitch: Double,
    ): Cross? {
        cross(image, fixed, center, vertical, pitch)?.let { return it }
        // A speck at the center can break every otherwise-valid row's cross-check.
        val offset = (pitch * 0.3).roundToInt()
        if (offset == 0) return null
        return cross(image, fixed - offset, center, vertical, pitch)
            ?: cross(image, fixed + offset, center, vertical, pitch)
    }

    /** Counts the five finder runs on the axis through the provisional center. */
    private fun cross(
        image: QrImage, fixed: Int, center: Int, vertical: Boolean, pitch: Double,
    ): Cross? {
        val runs = IntArray(5)
        val extent = if (vertical) image.height else image.width
        val limit = (pitch * 4.5 + 3).roundToInt()
        fun dark(p: Int) = if (vertical) image.dark(fixed, p) else image.dark(p, fixed)
        if (!dark(center)) return null
        var left = center
        var right = center + 1
        for (i in 0..2) {
            val darkRun = i != 1
            while (left >= 0 && dark(left) == darkRun && runs[2 - i] < limit) {
                runs[2 - i]++
                left--
            }
            while (right < extent && dark(right) == darkRun && runs[2 + i] < limit) {
                runs[2 + i]++
                right++
            }
        }
        val refined = finderPitch(runs) ?: return null
        if (refined < pitch * 0.52 || refined > pitch * 1.9) return null
        return Cross(right - runs[4] - runs[3] - runs[2] / 2.0 - 0.5, refined)
    }

    private fun findPatterns(image: QrImage): List<Finder> {
        val candidates = mutableListOf<Finder>()
        for (y in 0 until image.height) {
            if (candidates.size == 96) {
                // Dense symbols can fill the shortlist above the bottom finder. Retain the
                // strongest finished tracks and give later rows room to accumulate hits.
                val (finished, active) = candidates.partition { y - it.y > 2 * it.pitch + 1 }
                candidates.clear()
                candidates.addAll(finished.sortedByDescending { it.hits }.take(16))
                candidates.addAll(active)
            }
            val runs = IntArray(5)
            var darkRun = false
            var length = 0
            for (x in 0..image.width) {
                val dark = image.dark(x, y)
                if (dark == darkRun) {
                    length++
                    continue
                }
                for (i in 0..3) runs[i] = runs[i + 1]
                runs[4] = length
                darkRun = dark
                length = 1
                if (dark) continue
                val pitch = finderPitch(runs) ?: continue
                val center = (x - runs[4] - runs[3] - runs[2] / 2.0 - 0.5).roundToInt()
                val vertical = refineCross(image, center, y, true, pitch) ?: continue
                val horizontal = refineCross(image, vertical.center.roundToInt(), center, false, vertical.pitch) ?: continue
                val found = Finder(horizontal.center, vertical.center, (horizontal.pitch + vertical.pitch) / 2)
                val previous = candidates.firstOrNull {
                    abs(it.x - found.x) <= it.pitch * 1.3 && abs(it.y - found.y) <= it.pitch * 1.3 &&
                        abs(it.pitch - found.pitch) <= it.pitch * 0.6
                }
                if (previous != null) {
                    previous.combine(found)
                } else if (candidates.size < 96) {
                    candidates.add(found)
                } else {
                    val weak = candidates.indexOfFirst { it.hits == 1 }
                    if (weak >= 0) candidates[weak] = found
                }
            }
        }
        return candidates.sortedByDescending { it.hits }.take(16)
    }

    private data class Triangle(
        val origin: Finder, val right: Finder, val bottom: Finder,
        val dimension: Double, val score: Double,
    )

    private fun finderTriangles(image: QrImage): List<Triangle> {
        val finders = findPatterns(image)
        val triangles = mutableListOf<Triangle>()
        for (a in finders) for ((j, b) in finders.withIndex()) {
            if (a === b) continue
            for (k in j + 1 until finders.size) {
                val c = finders[k]
                if (a === c) continue
                val bx = b.x - a.x
                val by = b.y - a.y
                val cx = c.x - a.x
                val cy = c.y - a.y
                val ab = hypot(bx, by)
                val ac = hypot(cx, cy)
                val aspect = minOf(ab, ac) / maxOf(ab, ac)
                val skew = abs(bx * cx + by * cy) / (ab * ac)
                if (aspect < 0.48 || skew > 0.45) continue
                // The scan axes overestimate finder pitch on a rotated square.
                val across = ab * ab / (maxOf(abs(bx), abs(by)) * (a.pitch + b.pitch) / 2)
                val down = ac * ac / (maxOf(abs(cx), abs(cy)) * (a.pitch + c.pitch) / 2)
                val dimension = 7 + (across + down) / 2
                if (dimension !in 15.0..105.0 || abs(across - down) > dimension * 0.27) continue
                val (right, bottom) = if (bx * cy - by * cx > 0) b to c else c to b
                val support = listOf(a, b, c).sumOf { minOf(it.hits / it.pitch, 3.0) }
                val score = support + aspect * 3 - skew * 5 - abs(across - down) / dimension * 4
                triangles.add(Triangle(a, right, bottom, dimension, score))
            }
        }
        return triangles.sortedByDescending { it.score }.take(18)
    }

    /** Along a finder baseline a homography scales the two ends in ratio (1 + g) squared.
     * Measure the outer edges on that same line, so rotation and unequal x/y pitch cancel. */
    private fun Triangle.finderPerspective(image: QrImage): Pair<Double, Double> {
        fun depth(end: Finder): Double {
            val length = hypot(end.x - origin.x, end.y - origin.y)
            val dx = (end.x - origin.x) / length
            val dy = (end.y - origin.y) / length
            fun width(finder: Finder): Double? {
                fun edge(direction: Int): Double? {
                    var transitions = 0
                    var previous = true
                    var distance = 0.0
                    while (distance <= finder.pitch * 7) {
                        val dark = image.dark(finder.x + direction * dx * distance, finder.y + direction * dy * distance)
                        if (dark != previous) {
                            if (++transitions == 3) return distance - 0.25
                            previous = dark
                        }
                        distance += 0.5
                    }
                    return null
                }
                return (edge(-1) ?: return null) + (edge(1) ?: return null)
            }
            val startWidth = width(origin) ?: return 0.0
            val endWidth = width(end) ?: return 0.0
            return (sqrt(startWidth / endWidth) - 1).coerceIn(-0.45, 0.65)
        }
        return depth(right) to depth(bottom)
    }

    private class QrGrid(
        private val triangle: Triangle, val size: Int,
        private val g: Double = 0.0, private val h: Double = 0.0,
    ) {
        private val origin = triangle.origin
        private val rx = triangle.right.x - origin.x
        private val ry = triangle.right.y - origin.y
        private val bx = triangle.bottom.x - origin.x
        private val by = triangle.bottom.y - origin.y
        private val span = (size - 7).toDouble()

        private fun dark(image: QrImage, x: Double, y: Double): Boolean {
            val u = (x - 3) / span
            val v = (y - 3) / span
            val divisor = 1 + g * u + h * v
            if (divisor <= 0) return false
            val a = (1 + g) * u / divisor
            val b = (1 + h) * v / divisor
            return image.dark(origin.x + rx * a + bx * b, origin.y + ry * a + by * b)
        }

        fun patternErrors(image: QrImage): Int {
            var wrong = 0
            for ((left, top) in listOf(0 to 0, size - 7 to 0, 0 to size - 7)) {
                for (y in 0..6) for (x in 0..6) {
                    val ring = maxOf(abs(x - 3), abs(y - 3))
                    if (dark(image, (left + x).toDouble(), (top + y).toDouble()) != (ring != 2)) wrong++
                }
            }
            for (i in 8 until size - 8) {
                val black = i % 2 == 0
                if (dark(image, i.toDouble(), 6.0) != black) wrong++
                if (dark(image, 6.0, i.toDouble()) != black) wrong++
            }
            return wrong
        }

        fun decode(image: QrImage): String? {
            val modules = sample(image)
            val version = (size - 17) / 4
            decodeSymbol(version, modules)?.let { return it }
            // Finder ordering normalizes rotation. A reflected image swaps the two module axes.
            for (y in 0 until size) for (x in 0 until y) {
                val bit = modules[y][x]
                modules[y][x] = modules[x][y]
                modules[x][y] = bit
            }
            return decodeSymbol(version, modules)
        }

        private fun sample(image: QrImage): Array<BooleanArray> = Array(size) { y ->
            BooleanArray(size) { x ->
                val center = dark(image, x.toDouble(), y.toDouble())
                val left = dark(image, x - 0.19, y.toDouble())
                val right = dark(image, x + 0.19, y.toDouble())
                if (center == left && left == right) center
                else {
                    val above = dark(image, x.toDouble(), y - 0.19)
                    val below = dark(image, x.toDouble(), y + 0.19)
                    val horizontal = if (left && right) 2 else if (left || right) 1 else 0
                    val vertical = if (above && below) 2 else if (above || below) 1 else 0
                    horizontal + vertical + (if (center) 1 else 0) >= 3
                }
            }
        }

        /** A fourth correspondence at the bottom-right alignment mark corrects perspective. */
        fun align(image: QrImage): List<QrGrid> {
            data class Match(val dx: Int, val dy: Int, val score: Double)
            val center = (size - 7).toDouble()
            val expected = (center - 3) / span
            val radius = (size / 7).coerceIn(3, 9) * 2
            val matches = mutableListOf<Match>()
            for (dy in -radius..radius) for (dx in -radius..radius) {
                val x = center + dx / 2.0
                val y = center + dy / 2.0
                if (!dark(image, x, y)) continue
                var mismatch = 0
                for (row in -2..2) for (column in -2..2) {
                    if (dark(image, x + column, y + row) != (maxOf(abs(row), abs(column)) != 1)) mismatch++
                }
                if (mismatch <= 5) matches.add(Match(dx, dy, mismatch + hypot(dx.toDouble(), dy.toDouble()) * 0.12))
            }
            val selected = mutableListOf<Match>()
            for (match in matches.sortedBy { it.score }) {
                if (selected.any { abs(it.dx - match.dx) <= 1 && abs(it.dy - match.dy) <= 1 }) continue
                selected.add(match)
                if (selected.size == 5) break
            }
            return selected.mapNotNull { match ->
                val u = expected + match.dx / (2 * span)
                val v = expected + match.dy / (2 * span)
                val depth = 1 + g * u + h * v
                val a = (1 + g) * u / depth
                val b = (1 + h) * v / depth
                val divisor = (1 - 2 * expected) / (1 - a - b)
                if (divisor !in 0.55..1.8) return@mapNotNull null
                val projectX = a * divisor / expected - 1
                val projectY = b * divisor / expected - 1
                if (projectX !in -0.6..0.8 || projectY !in -0.6..0.8) return@mapNotNull null
                QrGrid(triangle, size, projectX, projectY)
            }
        }
    }

    private fun decodeSymbol(version: Int, grid: Array<BooleanArray>): String? {
        val size = grid.size
        fun bit(x: Int, y: Int, index: Int) = if (grid[y][x]) 1 shl index else 0
        if (version >= 7) {
            val expected = bch(version, 12, 0x1f25)
            var first = 0
            var second = 0
            for (i in 0..17) {
                val a = size - 11 + i % 3
                val b = i / 3
                first = first or bit(a, b, i)
                second = second or bit(b, a, i)
            }
            if (minOf((expected xor first).countOneBits(), (expected xor second).countOneBits()) > 3) return null
        }
        var first = 0
        var second = 0
        for (i in 0..14) {
            first = first or when (i) {
                in 0..5 -> bit(8, i, i)
                6 -> bit(8, 7, i)
                7 -> bit(8, 8, i)
                8 -> bit(7, 8, i)
                else -> bit(14 - i, 8, i)
            }
            second = second or if (i < 8) bit(size - 1 - i, 8, i) else bit(8, size - 15 + i, i)
        }
        val formats = (0..31).map { value ->
            val code = bch(value, 10, 0x537) xor 0x5412
            value to minOf((code xor first).countOneBits(), (code xor second).countOneBits())
        }.filter { it.second <= 3 }.sortedBy { it.second }
        val reserved = reservedModules(version, size)
        for ((value) in formats) {
            val level = when (value shr 3) {
                1 -> 0 // L
                0 -> 1 // M
                3 -> 2 // Q
                else -> 3 // H
            }
            val codewords = readCodewords(grid, reserved, value and 7)
            val data = correctBlocks(codewords, version, level) ?: continue
            decodeSegments(data, version)?.let { return it }
        }
        return null
    }

    private fun bch(value: Int, degree: Int, polynomial: Int): Int {
        var remainder = value shl degree
        for (i in 31 - remainder.countLeadingZeroBits() downTo degree) {
            if (remainder and (1 shl i) != 0) remainder = remainder xor (polynomial shl (i - degree))
        }
        return (value shl degree) or remainder
    }

    private fun reservedModules(version: Int, size: Int): Array<BooleanArray> {
        val reserved = Array(size) { BooleanArray(size) }
        fun mark(x: Int, y: Int, width: Int, height: Int) {
            for (row in y until y + height) reserved[row].fill(true, x, x + width)
        }
        mark(0, 0, 9, 9)
        mark(size - 8, 0, 8, 9)
        mark(0, size - 8, 9, 8)
        mark(0, 6, size, 1)
        mark(6, 0, 1, size)
        if (version >= 7) {
            mark(size - 11, 0, 3, 6)
            mark(0, size - 11, 6, 3)
        }
        val alignment = ALIGNMENT[version - 1]
        for (y in alignment) for (x in alignment) {
            if ((x == 6 && (y == 6 || y == size - 7)) || (x == size - 7 && y == 6)) continue
            mark(x - 2, y - 2, 5, 5)
        }
        return reserved
    }

    private fun readCodewords(
        grid: Array<BooleanArray>, reserved: Array<BooleanArray>, mask: Int,
    ): IntArray {
        val data = IntArray(reserved.sumOf { row -> row.count { !it } } / 8)
        var offset = 0
        var right = grid.lastIndex
        var upwards = true
        while (right >= 1) {
            if (right == 6) right--
            for (row in grid.indices) {
                val y = if (upwards) grid.lastIndex - row else row
                for (x in right downTo right - 1) {
                    if (reserved[y][x] || offset >= data.size * 8) continue
                    val bit = if (grid[y][x] xor isMasked(mask, x, y)) 1 else 0
                    data[offset / 8] = data[offset / 8] or (bit shl (7 - offset % 8))
                    offset++
                }
            }
            right -= 2
            upwards = !upwards
        }
        return data
    }

    private fun isMasked(mask: Int, x: Int, y: Int): Boolean = when (mask) {
        0 -> (x + y) % 2 == 0
        1 -> y % 2 == 0
        2 -> x % 3 == 0
        3 -> (x + y) % 3 == 0
        4 -> (y / 2 + x / 3) % 2 == 0
        5 -> x * y % 2 + x * y % 3 == 0
        6 -> (x * y % 2 + x * y % 3) % 2 == 0
        else -> ((x + y) % 2 + x * y % 3) % 2 == 0
    }

    private fun correctBlocks(codewords: IntArray, version: Int, level: Int): IntArray? {
        val parity = PARITY_PER_BLOCK[level][version - 1]
        val blockCount = BLOCK_COUNT[level][version - 1]
        val shortLength = codewords.size / blockCount
        val shortCount = blockCount - codewords.size % blockCount
        val blocks = Array(blockCount) { i -> IntArray(shortLength + if (i < shortCount) 0 else 1) }
        var offset = 0
        for (i in 0..shortLength - parity) for (block in blocks) {
            if (i < block.size - parity) block[i] = codewords[offset++]
        }
        for (i in 0 until parity) for (block in blocks) block[block.size - parity + i] = codewords[offset++]
        check(offset == codewords.size)
        val detection = when (version) {
            1 -> intArrayOf(3, 2, 1, 1)[level]
            2 -> if (level == 0) 2 else 0
            3 -> if (level == 0) 1 else 0
            else -> 0
        }
        val data = IntArray(codewords.size - parity * blockCount)
        offset = 0
        for (block in blocks) {
            if (!QrReedSolomon.correct(block, parity, (parity - detection) / 2)) return null
            block.copyInto(data, offset, endIndex = block.size - parity)
            offset += block.size - parity
        }
        return data
    }

    private class Bits(private val data: IntArray) {
        private var position = 0
        val remaining: Int get() = data.size * 8 - position

        fun read(count: Int): Int? {
            if (remaining < count) return null
            var value = 0
            repeat(count) {
                value = (value shl 1) or ((data[position / 8] shr (7 - position % 8)) and 1)
                position++
            }
            return value
        }

        fun validPadding(): Boolean {
            if (read((8 - position % 8) % 8) != 0) return false
            var pad = 0xec
            while (remaining > 0) {
                if (read(8) != pad) return false
                pad = pad xor (0xec xor 0x11)
            }
            return true
        }
    }

    private fun decodeSegments(data: IntArray, version: Int): String? {
        val bits = Bits(data)
        val output = StringBuilder()
        var encoding = 0
        while (bits.remaining > 0) {
            val mode = bits.read(minOf(4, bits.remaining)) ?: return null
            if (mode == 0) {
                if (!bits.validPadding()) return null
                break
            }
            if (mode == 7) {
                val first = bits.read(8) ?: return null
                encoding = when {
                    first < 128 -> first
                    first and 0xc0 == 0x80 -> ((first and 0x3f) shl 8) or (bits.read(8) ?: return null)
                    first and 0xe0 == 0xc0 -> ((first and 0x1f) shl 16) or (bits.read(16) ?: return null)
                    else -> return null
                }
                if (encoding != 3 && encoding != 26) return null
                continue
            }
            val countWidth = when (mode) {
                1 -> if (version < 10) 10 else 12
                2 -> if (version < 10) 9 else 11
                4 -> if (version < 10) 8 else 16
                else -> return null
            }
            val count = bits.read(countWidth) ?: return null
            if (count <= 0 || count > bits.remaining) return null
            when (mode) {
                1 -> if (!appendNumeric(bits, count, output)) return null
                2 -> if (!appendAlphanumeric(bits, count, output)) return null
                4 -> {
                    if (count > bits.remaining / 8) return null
                    val bytes = ByteArray(count) { checkNotNull(bits.read(8)).toByte() }
                    val text = if (encoding == 3) bytes.toString(Charsets.ISO_8859_1) else try {
                        Charsets.UTF_8.newDecoder().decode(ByteBuffer.wrap(bytes)).toString()
                    } catch (_: CharacterCodingException) {
                        if (encoding == 26) return null else bytes.toString(Charsets.ISO_8859_1)
                    }
                    output.append(text)
                }
            }
        }
        return output.toString().takeIf { it.isNotEmpty() }
    }

    private fun appendNumeric(bits: Bits, count: Int, output: StringBuilder): Boolean {
        var remaining = count
        while (remaining > 0) {
            val length = minOf(remaining, 3)
            val value = bits.read(3 * length + 1) ?: return false
            val maximum = when (length) {
                1 -> 9
                2 -> 99
                else -> 999
            }
            if (value > maximum) return false
            output.append(value.toString().padStart(length, '0'))
            remaining -= length
        }
        return true
    }

    private fun appendAlphanumeric(bits: Bits, count: Int, output: StringBuilder): Boolean {
        repeat(count / 2) {
            val value = bits.read(11) ?: return false
            if (value >= 45 * 45) return false
            output.append(ALPHANUMERIC[value / 45])
            output.append(ALPHANUMERIC[value % 45])
        }
        if (count % 2 != 0) {
            val last = bits.read(6) ?: return false
            output.append(ALPHANUMERIC.getOrNull(last) ?: return false)
        }
        return true
    }

    private const val ALPHANUMERIC = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZ $%*+-./:"

    // ISO/IEC 18004 Model 2 alignment centers and error-correction block layout.
    private val ALIGNMENT = arrayOf(
        intArrayOf(), intArrayOf(6, 18), intArrayOf(6, 22), intArrayOf(6, 26), intArrayOf(6, 30),
        intArrayOf(6, 34), intArrayOf(6, 22, 38), intArrayOf(6, 24, 42), intArrayOf(6, 26, 46),
        intArrayOf(6, 28, 50), intArrayOf(6, 30, 54), intArrayOf(6, 32, 58), intArrayOf(6, 34, 62),
        intArrayOf(6, 26, 46, 66), intArrayOf(6, 26, 48, 70), intArrayOf(6, 26, 50, 74),
        intArrayOf(6, 30, 54, 78), intArrayOf(6, 30, 56, 82), intArrayOf(6, 30, 58, 86), intArrayOf(6, 34, 62, 90),
    )
    private val PARITY_PER_BLOCK = arrayOf(
        intArrayOf(7, 10, 15, 20, 26, 18, 20, 24, 30, 18, 20, 24, 26, 30, 22, 24, 28, 30, 28, 28),
        intArrayOf(10, 16, 26, 18, 24, 16, 18, 22, 22, 26, 30, 22, 22, 24, 24, 28, 28, 26, 26, 26),
        intArrayOf(13, 22, 18, 26, 18, 24, 18, 22, 20, 24, 28, 26, 24, 20, 30, 24, 28, 28, 26, 30),
        intArrayOf(17, 28, 22, 16, 22, 28, 26, 26, 24, 28, 24, 28, 22, 24, 24, 30, 28, 28, 26, 28),
    )
    private val BLOCK_COUNT = arrayOf(
        intArrayOf(1, 1, 1, 1, 1, 2, 2, 2, 2, 4, 4, 4, 4, 4, 6, 6, 6, 6, 7, 8),
        intArrayOf(1, 1, 1, 2, 2, 4, 4, 4, 5, 5, 5, 8, 9, 9, 10, 10, 11, 13, 14, 16),
        intArrayOf(1, 1, 2, 2, 4, 4, 6, 6, 8, 8, 8, 10, 12, 16, 12, 17, 16, 18, 21, 20),
        intArrayOf(1, 1, 2, 4, 4, 4, 5, 6, 8, 8, 11, 11, 16, 16, 18, 16, 19, 21, 25, 25),
    )
}

private object QrReedSolomon {
    private val exponent = IntArray(510)
    private val log = IntArray(256)

    init {
        var value = 1
        for (i in 0 until 255) {
            exponent[i] = value
            exponent[i + 255] = value
            log[value] = i
            value = value shl 1
            if (value and 256 != 0) value = value xor 0x11d
        }
    }

    private fun multiply(a: Int, b: Int): Int = if (a == 0 || b == 0) 0 else exponent[log[a] + log[b]]
    private fun inverse(a: Int): Int = exponent[255 - log[a]]

    private fun syndromes(block: IntArray, parity: Int): IntArray = IntArray(parity) { i ->
        block.fold(0) { value, symbol -> multiply(value, exponent[i]) xor symbol }
    }

    fun correct(block: IntArray, parity: Int, correctable: Int): Boolean {
        val syndrome = syndromes(block, parity)
        if (syndrome.all { it == 0 }) return true
        // Berlekamp–Massey: find the shortest recurrence of the syndrome sequence.
        val locator = IntArray(parity + 1).apply { this[0] = 1 }
        var previous = locator.copyOf()
        var previousDiscrepancy = 1
        var shift = 1
        var degree = 0
        for (i in syndrome.indices) {
            var discrepancy = syndrome[i]
            for (j in 1..degree) discrepancy = discrepancy xor multiply(locator[j], syndrome[i - j])
            if (discrepancy == 0) {
                shift++
                continue
            }
            val saved = locator.copyOf()
            val scale = multiply(discrepancy, inverse(previousDiscrepancy))
            for (j in 0..parity - shift) locator[j + shift] = locator[j + shift] xor multiply(scale, previous[j])
            if (degree * 2 <= i) {
                degree = i + 1 - degree
                previous = saved
                previousDiscrepancy = discrepancy
                shift = 1
            } else {
                shift++
            }
        }
        if (degree !in 1..correctable) return false

        // Chien search over the shortened block. A locator root must identify a real codeword.
        val positions = block.indices.filter { index ->
            val root = inverse(exponent[block.lastIndex - index])
            var value = 0
            for (i in degree downTo 0) value = multiply(value, root) xor locator[i]
            value == 0
        }
        if (positions.size != degree) return false

        // The first syndromes form a Vandermonde system for the error magnitudes.
        val equations = Array(degree) { row ->
            IntArray(degree + 1) { column ->
                if (column == degree) syndrome[row]
                else exponent[(row * (block.lastIndex - positions[column])) % 255]
            }
        }
        for (column in 0 until degree) {
            val pivot = (column until degree).firstOrNull { equations[it][column] != 0 } ?: return false
            val row = equations[pivot]
            equations[pivot] = equations[column]
            equations[column] = row
            val scale = inverse(row[column])
            for (i in column..degree) row[i] = multiply(row[i], scale)
            for ((index, other) in equations.withIndex()) {
                if (index == column) continue
                val factor = other[column]
                for (i in column..degree) other[i] = other[i] xor multiply(row[i], factor)
            }
        }
        for ((i, position) in positions.withIndex()) block[position] = block[position] xor equations[i][degree]
        return syndromes(block, parity).all { it == 0 }
    }
}
