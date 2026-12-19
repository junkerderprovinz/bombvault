package bombvault.halleluja.design.model

import android.content.SharedPreferences

/** A few typed values that outlive the process. */
interface Values {
    fun text(key: String, default: String = ""): String
    fun flag(key: String, default: Boolean = false): Boolean
    fun number(key: String, default: Int = 0): Int
    fun put(key: String, value: String)
    fun put(key: String, value: Boolean)
    fun put(key: String, value: Int)
    fun all(): Map<String, Any?>
}

class PrefsValues(private val prefs: SharedPreferences) : Values {
    override fun text(key: String, default: String) = prefs.getString(key, default) ?: default
    override fun flag(key: String, default: Boolean) = prefs.getBoolean(key, default)
    override fun number(key: String, default: Int) = prefs.getInt(key, default)
    override fun put(key: String, value: String) = prefs.edit().putString(key, value).apply()
    override fun put(key: String, value: Boolean) = prefs.edit().putBoolean(key, value).apply()
    override fun put(key: String, value: Int) = prefs.edit().putInt(key, value).apply()
    override fun all(): Map<String, Any?> = prefs.all
}

class MemoryValues : Values {
    private val map = mutableMapOf<String, Any>()
    override fun text(key: String, default: String) = map[key] as? String ?: default
    override fun flag(key: String, default: Boolean) = map[key] as? Boolean ?: default
    override fun number(key: String, default: Int) = map[key] as? Int ?: default
    override fun put(key: String, value: String) { map[key] = value }
    override fun put(key: String, value: Boolean) { map[key] = value }
    override fun put(key: String, value: Int) { map[key] = value }
    override fun all(): Map<String, Any?> = map.toMap()
}

enum class Theme { Light, Dark, System }

/** Where the backups are kept: the kind of place, its name for the person and the engine's repository. */
data class Storage(val kind: String, val label: String, val repo: String)

/** The choices the person made in the app, kept on the phone. */
class PhoneStore(private val v: Values) {
    var welcomed: Boolean
        get() = v.flag("welcomed")
        set(on) = v.put("welcomed", on)

    /** Whether this phone backs itself up, which is what the Sichern and Wiederherstellen tabs are for. */
    var phoneMode: Boolean
        get() = v.flag("phone")
        set(on) = v.put("phone", on)

    var storage: Storage?
        get() = v.text("storage.repo").takeIf { it.isNotEmpty() }?.let { Storage(v.text("storage.kind"), v.text("storage.label"), it) }
        set(s) {
            v.put("storage.kind", s?.kind ?: "")
            v.put("storage.label", s?.label ?: "")
            v.put("storage.repo", s?.repo ?: "")
        }

    var theme: Theme
        get() = runCatching { Theme.valueOf(v.text("theme", Theme.System.name)) }.getOrDefault(Theme.System)
        set(t) = v.put("theme", t.name)

    var keyWritten: Boolean
        get() = v.flag("keyWritten")
        set(on) = v.put("keyWritten", on)

    var scheduleOn: Boolean
        get() = v.flag("sched.on", true)
        set(on) = v.put("sched.on", on)

    var scheduleMinutes: Int
        get() = v.number("sched.min", 120)
        set(m) = v.put("sched.min", m)

    var repeat: Repeat
        get() = Repeat.entries.firstOrNull { it.key == v.text("sched.rep") } ?: Repeat.Daily
        set(r) = v.put("sched.rep", r.key)

    var onlyWifi: Boolean
        get() = v.flag("sched.wifi", true)
        set(on) = v.put("sched.wifi", on)

    var onlyCharging: Boolean
        get() = v.flag("sched.charge", true)
        set(on) = v.put("sched.charge", on)

    var templateId: String
        get() = v.text("sched.template")
        set(id) = v.put("sched.template", id)

    /** Packages left out of the backup, which the engine takes as part of what each run names. */
    var excluded: Set<String>
        get() = v.text("excluded").split('\n').filter { it.isNotEmpty() }.toSet()
        set(s) = v.put("excluded", s.joinToString("\n"))

    fun group(key: String): Boolean = v.flag("group.$key", true)

    fun setGroup(key: String, on: Boolean) = v.put("group.$key", on)

    var lastRun: Long
        get() = v.text("lastRun", "0").toLong()
        set(t) = v.put("lastRun", t.toString())

    var dismissedWarning: String
        get() = v.text("dismissed")
        set(s) = v.put("dismissed", s)

    /** The choices a settings file carries to another phone, as text by key. The place of the backups stays out, since it names this phone's engine. */
    fun snapshot(): Map<String, String> =
        v.all().filterKeys(::carried).mapValues { it.value.toString() }

    /** Takes back what [snapshot] wrote, and ignores every key it does not know or whose value does not fit. */
    fun restore(values: Map<String, String>) {
        for ((k, text) in values) {
            if (!carried(k)) continue
            when {
                k == "sched.min" -> text.toIntOrNull()?.let { v.put(k, it) }
                k == "keyWritten" || k.startsWith("group.") || k in SWITCHES -> text.toBooleanStrictOrNull()?.let { v.put(k, it) }
                else -> v.put(k, text)
            }
        }
    }

    private fun carried(key: String) = key != "sched.template" && CARRIED.any { key == it || key.startsWith("$it.") }

    private companion object {
        val CARRIED = listOf("theme", "keyWritten", "sched", "excluded", "group")
        val SWITCHES = setOf("sched.on", "sched.wifi", "sched.charge")
    }
}
