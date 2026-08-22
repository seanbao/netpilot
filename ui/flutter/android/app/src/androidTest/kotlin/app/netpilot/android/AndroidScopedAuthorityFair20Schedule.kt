package app.netpilot.android

import org.json.JSONArray
import org.json.JSONObject

/** The frozen host schedule, with a separately declared physical transport. */
internal object AndroidScopedAuthorityFair20Schedule {
    const val REQUEST_MS = 15_000L
    const val ARM_MS = 180_000L
    const val RUN_MS = 14_400_000L
    const val CLEANUP_MS = 5_000L
    const val V1_SHA = "8a2c8463e988ecd37175085d240ce2fd4ef0851cdbb9b92ad3f59a826c7fc0b9"
    const val V2_SHA = "b72eb174da6c57d54e03931fdddcbbd9289cc230038b854a6c1899d6d351aa30"
    val arms = listOf("original_yaml", "native_fallback", "scoped_netpilot")

    data class Cell(val scenario: String, val block: Int, val arm: String,
        val phase: String, val ordinal: Int, val target: String, val requestID: String) {
        fun json() = JSONObject().put("scenario", scenario).put("block", block).put("arm", arm)
            .put("phase", phase).put("ordinal", ordinal).put("target", target).put("request_id", requestID)
    }
    data class Pair(val scenario: String, val block: Int, val pairID: String,
        val armOrder: List<String>, val cells: Map<String, List<Cell>>) {
        fun json() = JSONObject().put("scenario", scenario).put("block", block).put("pair_id", pairID)
            .put("arm_order", JSONArray(armOrder)).put("cells", JSONArray(armOrder.flatMap { cells.getValue(it) }.map { it.json() }))
    }

    fun schedule(global: String): List<Pair> {
        require(Regex("[0-9a-f]{16}").matches(global))
        var state = 20261004u
        val result = ArrayList<Pair>(60)
        for (scenario in listOf("E1", "E2", "E3")) for (block in 1..20) {
            val order = arms.toMutableList()
            for (i in 2 downTo 1) {
                state = state xor (state shl 13)
                state = state xor (state shr 17)
                state = state xor (state shl 5)
                val j = (state % (i + 1).toUInt()).toInt()
                val old = order[i]; order[i] = order[j]; order[j] = old
            }
            val targets = when (scenario) {
                "E1" -> listOf("A")
                "E2" -> listOf("B")
                else -> if (block % 2 == 0) listOf("B", "A") else listOf("A", "B")
            }
            val cells = arms.associateWith { arm -> listOf("cold", "warm").flatMap { phase ->
                targets.mapIndexed { i, target ->
                    val id = "$global/$scenario/$block/$arm/$phase/${i + 1}/$target"
                    Cell(scenario, block, arm, phase, i + 1, target, "req-" + targetLabSHA256(id.toByteArray()).take(32))
                }
            } }
            result += Pair(scenario, block, targetLabSHA256("$global/$scenario/$block".toByteArray()).take(16), order, cells)
        }
        val cells = result.flatMap { it.cells.values.flatten() }
        check(result.size == 60 && cells.size == 480 && cells.map { it.requestID }.toSet().size == 480)
        val counts = cells.groupingBy { listOf(it.scenario, it.arm, it.phase, it.target) }.eachCount()
        check(counts.size == 24 && counts.values.toSet() == setOf(20))
        return result
    }
}
