package app.netpilot.android

import android.content.ContentValues
import android.database.Cursor
import android.database.sqlite.SQLiteDatabase
import java.nio.ByteBuffer
import java.security.MessageDigest
import org.json.JSONArray
import org.json.JSONObject

/**
 * Hash-only, transaction-local evidence of LOGICAL Host receipt GC, not a second receipt store.
 * Format 1 row digest: domain, sorted column names, SQLite type and length-prefixed typed bytes.
 * There is no payload, URL, configuration or credential in the persisted projection.
 * Query/verification window is seven days from recordedUnixMs. Within that window capacity
 * exhaustion refuses the original GC CAS; it never drops protected evidence to make room.
 */
internal class AndroidHostHistoryGcWitnessSqliteDataAccess(
    private val database: SQLiteDatabase,
    private val clock: () -> Long = System::currentTimeMillis,
) {
    fun recordLogicalDeletion(
        current: AndroidHostDurableAggregate,
        candidate: AndroidHostDurableAggregate,
    ) {
        check(database.inTransaction()) { "Host GC witness requires its Authority transaction" }
        val removed = current.commands.keys - candidate.commands.keys
        if (removed.isEmpty()) return // Physical replacement of retained rows is NOT GC.
        check(AndroidHostHistoryCompactionReverseGate.accepts(current, candidate)) {
            "Host GC witness refuses an unsafe history transition"
        }
        check(current.version.lineage == candidate.version.lineage &&
            candidate.version.generation == current.version.generation + 1) {
            "Host GC witness requires the exact business CAS successor"
        }
        val now = clock()
        check(now > 0 && now <= Long.MAX_VALUE - WINDOW_MS) { "Host GC witness clock is invalid" }
        val lastRecorded = database.rawQuery(
            "SELECT coalesce(max(recorded_unix_ms), 0) FROM $TABLE", null,
        ).use { check(it.moveToFirst()); it.getLong(0) }
        check(now >= lastRecorded) {
            "Host GC witness clock moved backwards; original GC CAS not committed"
        }
        val pins = AndroidHostHistoryPinPolicy.derive(current).values.sortedWith(
            compareBy({ it.reason.name }, { pinIdentity(it) }),
        )
        val bundles = JSONArray()
        val ordered = removed.sortedWith(compareBy({ current.commands.getValue(it).createdUnixMs }, { it }))
        for (id in ordered) {
            val command = current.commands.getValue(id)
            val effects = current.effectHistories.getValue(id).sortedBy { it.ordinal }
            val commandRow = oneRow("host_commands", "logical_id", id)
            val manifest = oneRow("host_command_effect_manifests", "command_logical_id", id)
            val effectRows = JSONArray()
            for (effect in effects) {
                effectRows.put(JSONObject().apply {
                    put("identity_sha256", identityDigest(effect.effectID))
                    put("command_identity_sha256", identityDigest(id))
                    put("ordinal", effect.ordinal)
                    put("row_sha256", oneRow("host_command_effects", "effect_id", effect.effectID))
                    put("state", effect.state.wireValue)
                    put("created_unix_ms", effect.createdUnixMs)
                    put("updated_unix_ms", effect.updatedUnixMs)
                    put("terminal_unix_ms", effect.terminalUnixMs)
                    put("pin_matches", 0)
                })
            }
            bundles.put(JSONObject().apply {
                put("identity_sha256", identityDigest(id))
                put("row_sha256", commandRow)
                put("manifest_row_sha256", manifest)
                put("manifest_effect_count", effects.size)
                put("state", command.state.wireValue)
                put("created_unix_ms", command.createdUnixMs)
                put("updated_unix_ms", command.updatedUnixMs)
                put("expires_unix_ms", command.ref.expiresUnixMs)
                put("terminal_unix_ms", command.terminalUnixMs)
                put("pin_matches", 0)
                put("effects", effectRows)
            })
        }
        val pinRows = JSONArray()
        pins.forEach { pin -> pinRows.put(JSONObject().apply {
            put("reason", pin.reason.name)
            put("target_kind", if (pin.target is AndroidHostHistoryPinTarget.Command) "command" else "effect")
            put("identity_sha256", identityDigest(pinIdentity(pin)))
        }) }
        val commandCutoff = ordered.maxOf { current.commands.getValue(it).createdUnixMs }
        val removedEffects = ordered.flatMap { current.effectHistories.getValue(it) }
        val payload = JSONObject().apply {
            put("format_version", FORMAT_VERSION)
            put("row_digest_version", ROW_DIGEST_VERSION)
            put("eligibility", "reverse-gate-terminal-unpinned-oldest-prefix-v1")
            put("recorded_unix_ms", now)
            put("retain_until_unix_ms", now + WINDOW_MS)
            put("host_lineage_sha256", identityDigest(current.version.lineage))
            put("predecessor_generation", current.version.generation)
            put("candidate_generation", candidate.version.generation)
            put("before_command_floor", current.dedupeFloorUnixMs)
            put("after_command_floor", candidate.dedupeFloorUnixMs)
            put("before_effect_floor", current.effectHistoryFloorUnixMs)
            put("after_effect_floor", candidate.effectHistoryFloorUnixMs)
            put("removed_command_cutoff", commandCutoff)
            put("removed_effect_cutoff", removedEffects.maxOfOrNull { it.createdUnixMs } ?: 0)
            put("predecessor_command_count", current.commands.size)
            put("predecessor_effect_count", current.effectHistories.values.sumOf { it.size })
            put("candidate_command_count", candidate.commands.size)
            put("candidate_effect_count", candidate.effectHistories.values.sumOf { it.size })
            put("removed_command_count", removed.size)
            put("removed_effect_count", removedEffects.size)
            put("retained_original_command_min", (current.commands.keys - removed).minOfOrNull {
                current.commands.getValue(it).createdUnixMs
            } ?: JSONObject.NULL)
            put("retained_original_effect_min", current.effectHistories.filterKeys { it !in removed }
                .values.flatten().minOfOrNull { it.createdUnixMs } ?: JSONObject.NULL)
            put("transaction_pin_count", pins.size)
            put("transaction_pins", pinRows)
            put("pin_policy", "transaction-current-host-derived-v1")
            put("ownership_row_sha256", oneRow("host_lifecycle_ownership", "singleton", "1"))
            put("artifact_lifecycle_row_sha256", oneRow("artifact_lifecycle_state", "singleton", "1"))
            put("bundles", bundles)
        }.toString().toByteArray(Charsets.UTF_8)
        check(payload.size <= MAX_EVENT_BYTES) { "Host GC witness event capacity exceeded" }
        // Clock rollback cannot expire evidence; an equal expiry remains protected.
        database.delete(TABLE, "retain_until_unix_ms < ?", arrayOf(now.toString()))
        // Preserve a dedicated witness reserve for Stop/cancellation consequences, recovery and
        // advancing admitted work. This does not expand their existing Host admission authority.
        val added = candidate.commands.keys - current.commands.keys
        val critical = added.isEmpty() || added.all {
            candidate.commands.getValue(it).ref.operation in setOf(
                AndroidHostCommandOperation.StopTunnel,
                AndroidHostCommandOperation.RecoverTunnelSession,
                AndroidHostCommandOperation.RestoreNativeRuntime,
            ) || candidate.commands.getValue(it).ref.operation.isInternalOperation()
        }
        val eventLimit = if (critical) MAX_EVENTS else MAX_EVENTS - RESERVE_EVENTS
        val byteLimit = if (critical) MAX_BYTES else MAX_BYTES - RESERVE_BYTES
        database.rawQuery("SELECT count(*), coalesce(sum(payload_bytes), 0) FROM $TABLE", null).use {
            check(it.moveToFirst())
            if (it.getLong(0) >= eventLimit || it.getLong(1) + payload.size > byteLimit) {
                throw AndroidHostHistoryGcWitnessCapacityException(
                    "Host GC witness protected window capacity exceeded; original GC CAS not committed",
                )
            }
        }
        database.insertOrThrow(TABLE, null, ContentValues().apply {
            put("format_version", FORMAT_VERSION)
            put("recorded_unix_ms", now)
            put("retain_until_unix_ms", now + WINDOW_MS)
            put("host_lineage_sha256", identityDigest(current.version.lineage))
            put("predecessor_generation", current.version.generation)
            put("candidate_generation", candidate.version.generation)
            put("payload_bytes", payload.size)
            put("payload_sha256", digest(payload))
            put("payload", payload)
        })
    }

    /** Read-only bounded recovery/export; never renews the window or repairs missing witnesses. */
    fun readWindow(): List<ByteArray> = database.rawQuery(
        "SELECT format_version, payload_bytes, payload_sha256, payload, recorded_unix_ms, " +
            "retain_until_unix_ms, host_lineage_sha256, predecessor_generation, candidate_generation " +
            "FROM $TABLE ORDER BY event_id",
        null,
    ).use { cursor -> buildList {
        var total = 0L
        while (cursor.moveToNext()) {
            check(cursor.getInt(0) == FORMAT_VERSION) { "unsupported Host GC witness" }
            val bytes = cursor.getBlob(3)
            total += bytes.size
            check(bytes.size == cursor.getInt(1) && digest(bytes) == cursor.getString(2) &&
                bytes.size <= MAX_EVENT_BYTES && total <= MAX_BYTES && size < MAX_EVENTS) {
                "Host GC witness digest or storage bound differs"
            }
            val event = JSONObject(String(bytes, Charsets.UTF_8))
            check(event.getInt("format_version") == FORMAT_VERSION &&
                event.getInt("row_digest_version") == ROW_DIGEST_VERSION &&
                event.getString("eligibility") == "reverse-gate-terminal-unpinned-oldest-prefix-v1" &&
                event.getLong("recorded_unix_ms") == cursor.getLong(4) &&
                event.getLong("retain_until_unix_ms") == cursor.getLong(5) &&
                event.getString("host_lineage_sha256") == cursor.getString(6) &&
                event.getLong("predecessor_generation") == cursor.getLong(7) &&
                event.getLong("candidate_generation") == cursor.getLong(8) &&
                cursor.getLong(8) == cursor.getLong(7) + 1) {
                "Host GC witness header does not bind its exact event"
            }
            validateEvent(event)
            add(bytes)
        }
    } }

    private fun validateEvent(event: JSONObject) {
        val bundles = event.getJSONArray("bundles")
        check(bundles.length() in 1..256 && bundles.length() == event.getInt("removed_command_count"))
        val commandIDs = mutableSetOf<String>()
        val effectIDs = mutableSetOf<String>()
        var commandMax = 0L
        var effectMax = 0L
        for (i in 0 until bundles.length()) {
            val bundle = bundles.getJSONObject(i)
            val id = bundle.getString("identity_sha256")
            check(validDigest(id) && commandIDs.add(id) &&
                validDigest(bundle.getString("row_sha256")) &&
                validDigest(bundle.getString("manifest_row_sha256")) &&
                AndroidHostCommandState.parse(bundle.getString("state")).terminal &&
                bundle.getLong("terminal_unix_ms") >= bundle.getLong("created_unix_ms") &&
                bundle.getLong("expires_unix_ms") > bundle.getLong("created_unix_ms") &&
                bundle.getInt("pin_matches") == 0)
            commandMax = maxOf(commandMax, bundle.getLong("created_unix_ms"))
            val effects = bundle.getJSONArray("effects")
            check(effects.length() == bundle.getInt("manifest_effect_count"))
            for (j in 0 until effects.length()) {
                val effect = effects.getJSONObject(j)
                val effectID = effect.getString("identity_sha256")
                check(validDigest(effectID) && effectIDs.add(effectID) &&
                    effect.getString("command_identity_sha256") == id &&
                    effect.getLong("ordinal") == j + 1L && validDigest(effect.getString("row_sha256")) &&
                    AndroidHostCommandEffectState.entries.any {
                        it.wireValue == effect.getString("state") && it.terminal
                    } &&
                    effect.getLong("terminal_unix_ms") >= effect.getLong("created_unix_ms") &&
                    effect.getInt("pin_matches") == 0)
                effectMax = maxOf(effectMax, effect.getLong("created_unix_ms"))
            }
        }
        check(effectIDs.size <= 2048 && effectIDs.size == event.getInt("removed_effect_count") &&
            commandMax == event.getLong("removed_command_cutoff") &&
            effectMax == event.getLong("removed_effect_cutoff") &&
            event.getLong("after_command_floor") == maxOf(event.getLong("before_command_floor"), commandMax) &&
            event.getLong("after_effect_floor") == maxOf(event.getLong("before_effect_floor"), effectMax) &&
            (event.isNull("retained_original_command_min") ||
                event.getLong("retained_original_command_min") > event.getLong("after_command_floor")) &&
            (event.isNull("retained_original_effect_min") ||
                event.getLong("retained_original_effect_min") > event.getLong("after_effect_floor")))
        val pins = event.getJSONArray("transaction_pins")
        check(pins.length() == event.getInt("transaction_pin_count") &&
            event.getString("pin_policy") == "transaction-current-host-derived-v1" &&
            validDigest(event.getString("ownership_row_sha256")) &&
            validDigest(event.getString("artifact_lifecycle_row_sha256")))
        for (i in 0 until pins.length()) {
            val pin = pins.getJSONObject(i)
            check(AndroidHostHistoryPinReason.entries.any { it.name == pin.getString("reason") })
            val id = pin.getString("identity_sha256")
            check(validDigest(id))
            check(when (pin.getString("target_kind")) {
                "command" -> id !in commandIDs
                "effect" -> id !in effectIDs
                else -> false
            })
        }
    }

    private fun validDigest(value: String): Boolean = value.length == 64 &&
        value.all { it in '0'..'9' || it in 'a'..'f' }

    private fun oneRow(table: String, column: String, identity: String): String = database.rawQuery(
        "SELECT * FROM $table WHERE $column = ?", arrayOf(identity),
    ).use { cursor ->
        check(cursor.moveToFirst()) { "Host GC witness original bundle row is missing" }
        val hash = rowDigest(cursor, table)
        check(!cursor.moveToNext()) { "Host GC witness original bundle row is duplicated" }
        hash
    }

    companion object {
        const val TABLE = "host_history_gc_witnesses"
        const val FORMAT_VERSION = 1
        const val ROW_DIGEST_VERSION = 1
        const val WINDOW_MS = 7L * 24 * 60 * 60 * 1000
        const val MAX_EVENTS = 4096L
        const val MAX_BYTES = 8L * 1024 * 1024
        const val RESERVE_EVENTS = 256L
        const val RESERVE_BYTES = 2L * 1024 * 1024
        const val MAX_EVENT_BYTES = 1024 * 1024

        fun identityDigest(value: String): String = digest(value.toByteArray(Charsets.UTF_8))

        /** Public to package tests/export readers; hashes every actual column, including NULL. */
        fun rowDigest(cursor: Cursor, table: String): String {
            val md = MessageDigest.getInstance("SHA-256")
            fun field(bytes: ByteArray) {
                md.update(ByteBuffer.allocate(4).putInt(bytes.size).array()); md.update(bytes)
            }
            field("netpilot-host-sqlite-row-v1".toByteArray(Charsets.UTF_8))
            field(table.toByteArray(Charsets.UTF_8))
            cursor.columnNames.sorted().forEach { name ->
                val i = cursor.getColumnIndexOrThrow(name)
                field(name.toByteArray(Charsets.UTF_8))
                val type = cursor.getType(i)
                md.update(type.toByte())
                field(when (type) {
                    Cursor.FIELD_TYPE_NULL -> byteArrayOf()
                    Cursor.FIELD_TYPE_INTEGER -> ByteBuffer.allocate(8).putLong(cursor.getLong(i)).array()
                    Cursor.FIELD_TYPE_FLOAT -> ByteBuffer.allocate(8).putDouble(cursor.getDouble(i)).array()
                    Cursor.FIELD_TYPE_STRING -> cursor.getString(i).toByteArray(Charsets.UTF_8)
                    Cursor.FIELD_TYPE_BLOB -> cursor.getBlob(i)
                    else -> error("unsupported SQLite type in Host GC witness")
                })
            }
            return md.digest().joinToString("") { "%02x".format(it.toInt() and 255) }
        }

        private fun digest(bytes: ByteArray): String = MessageDigest.getInstance("SHA-256")
            .digest(bytes).joinToString("") { "%02x".format(it.toInt() and 255) }

        private fun pinIdentity(pin: AndroidHostHistoryPin): String = when (val target = pin.target) {
            is AndroidHostHistoryPinTarget.Command -> target.logicalID
            is AndroidHostHistoryPinTarget.Effect -> target.effectID
        }
    }
}

internal class AndroidHostHistoryGcWitnessCapacityException(message: String) :
    IllegalStateException(message)
