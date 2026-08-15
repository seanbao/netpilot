package app.netpilot.android

import android.content.SharedPreferences

internal class FakeSharedPreferences(
    var commitSucceeds: Boolean = true,
) : SharedPreferences {
    private val values = linkedMapOf<String, Any?>()

    override fun getAll(): MutableMap<String, *> = values.toMutableMap()

    override fun getString(key: String, defValue: String?): String? =
        values[key] as? String ?: defValue

    override fun getStringSet(
        key: String,
        defValues: MutableSet<String>?,
    ): MutableSet<String>? {
        @Suppress("UNCHECKED_CAST")
        return (values[key] as? Set<String>)?.toMutableSet() ?: defValues
    }

    override fun getInt(key: String, defValue: Int): Int =
        values[key] as? Int ?: defValue

    override fun getLong(key: String, defValue: Long): Long =
        values[key] as? Long ?: defValue

    override fun getFloat(key: String, defValue: Float): Float =
        values[key] as? Float ?: defValue

    override fun getBoolean(key: String, defValue: Boolean): Boolean =
        values[key] as? Boolean ?: defValue

    override fun contains(key: String): Boolean = values.containsKey(key)

    override fun edit(): SharedPreferences.Editor = Editor()

    override fun registerOnSharedPreferenceChangeListener(
        listener: SharedPreferences.OnSharedPreferenceChangeListener?,
    ) = Unit

    override fun unregisterOnSharedPreferenceChangeListener(
        listener: SharedPreferences.OnSharedPreferenceChangeListener?,
    ) = Unit

    private inner class Editor : SharedPreferences.Editor {
        private val pending = linkedMapOf<String, Any?>()
        private val removals = mutableSetOf<String>()
        private var clearRequested = false

        override fun putString(key: String, value: String?): SharedPreferences.Editor =
            put(key, value)

        override fun putStringSet(
            key: String,
            values: MutableSet<String>?,
        ): SharedPreferences.Editor = put(key, values?.toSet())

        override fun putInt(key: String, value: Int): SharedPreferences.Editor =
            put(key, value)

        override fun putLong(key: String, value: Long): SharedPreferences.Editor =
            put(key, value)

        override fun putFloat(key: String, value: Float): SharedPreferences.Editor =
            put(key, value)

        override fun putBoolean(key: String, value: Boolean): SharedPreferences.Editor =
            put(key, value)

        override fun remove(key: String): SharedPreferences.Editor {
            removals.add(key)
            pending.remove(key)
            return this
        }

        override fun clear(): SharedPreferences.Editor {
            clearRequested = true
            pending.clear()
            removals.clear()
            return this
        }

        override fun commit(): Boolean {
            if (!commitSucceeds) {
                return false
            }
            apply()
            return true
        }

        override fun apply() {
            if (clearRequested) {
                values.clear()
            }
            for (key in removals) {
                values.remove(key)
            }
            values.putAll(pending)
        }

        private fun put(key: String, value: Any?): SharedPreferences.Editor {
            pending[key] = value
            removals.remove(key)
            return this
        }
    }
}
