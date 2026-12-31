package bombvault.halleluja.design.model

import android.content.SharedPreferences
import bombvault.halleluja.design.engine.AndroidStatus
import io.github.junkerderprovinz.glimstone.GlimSignInScene
import java.time.DayOfWeek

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

/** Where the backups are kept: the kind of place, its name for the person, the engine's repository and, on the phone itself, the folder. */
data class Storage(val kind: String, val label: String, val repo: String, val path: String = "")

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
        get() = v.text("storage.repo").takeIf { it.isNotEmpty() }?.let { Storage(v.text("storage.kind"), v.text("storage.label"), it, v.text("storage.path")) }
        set(s) {
            v.put("storage.kind", s?.kind ?: "")
            v.put("storage.label", s?.label ?: "")
            v.put("storage.repo", s?.repo ?: "")
            v.put("storage.path", s?.path ?: "")
        }

    var theme: Theme
        get() = v.one("theme", Theme.System)
        set(t) = v.put("theme", t.name)

    var keyWritten: Boolean
        get() = v.flag("keyWritten")
        set(on) = v.put("keyWritten", on)

    var scheduleOn: Boolean
        get() = v.flag("sched.on", true)
        set(on) = v.put("sched.on", on)

    var timing: Timing
        get() = Timing(
            rhythm = v.one("sched.mode", Rhythm.Daily),
            count = v.number("sched.n", 1).coerceAtLeast(1),
            span = v.one("sched.unit", Span.Days),
            days = DayOfWeek.entries.filter { it.name in v.text("sched.days").split(',') }.toSet().ifEmpty { Timing.WORKDAYS },
            minutes = v.number("sched.min", 120).mod(24 * 60),
        )
        set(t) {
            v.put("sched.mode", t.rhythm.name)
            v.put("sched.n", t.count)
            v.put("sched.unit", t.span.name)
            v.put("sched.days", t.days.joinToString(",") { it.name })
            v.put("sched.min", t.minutes)
        }

    var onlyWifi: Boolean
        get() = v.flag("sched.wifi", true)
        set(on) = v.put("sched.wifi", on)

    var onlyCharging: Boolean
        get() = v.flag("sched.charge", true)
        set(on) = v.put("sched.charge", on)

    /** How many backups of each app and folder stay, or 0 while nobody chose, when the engine keeps [DEFAULT_KEEP] of an app and all of a folder. */
    var keep: Int
        get() = v.number("sched.keep")
        set(n) = v.put("sched.keep", n)

    /** The battery level in percent a planned backup waits for, or 0 for none. */
    var minBattery: Int
        get() = v.number("sched.battery")
        set(n) = v.put("sched.battery", n)

    var templateId: String
        get() = v.text("sched.template")
        set(id) = v.put("sched.template", id)

    /** Packages left out of the backup, which the engine takes as part of what each run names. */
    var excluded: Set<String>
        get() = packages("excluded")
        set(s) = v.put("excluded", s.joinToString("\n"))

    /** Packages whose permissions stay out of their backups. */
    var withoutPermissions: Set<String>
        get() = packages("withoutPermissions")
        set(s) = v.put("withoutPermissions", s.joinToString("\n"))

    /** Whether the saved Wi-Fi networks go into the backup. */
    var wifi: Boolean
        get() = v.flag("wifi", true)
        set(on) = v.put("wifi", on)

    /** Which records of the phone go into the backup. */
    var records: Set<PhoneRecord>
        get() = PhoneRecord.entries.filter { v.flag("records.${it.engine}", true) }.toSet()
        set(chosen) {
            PhoneRecord.entries.forEach { v.put("records.${it.engine}", it in chosen) }
            askedRecords = askedRecords intersect chosen
        }

    /** Which records also go into the backup when an account holds them. */
    var accounts: Set<PhoneRecord>
        get() = PhoneRecord.entries.filter { v.flag(accountsKey(it)) }.toSet()
        set(chosen) = PhoneRecord.entries.filter { it.inAccounts }.forEach { v.put(accountsKey(it), it in chosen) }

    /** The records Android let the app read when it was last asked. A backup that cannot read one of them any more fails. */
    var allowed: Set<PhoneRecord>
        get() = recordsOf("allowed")
        private set(s) = v.put("allowed", s.joinToString("\n") { it.engine })

    /** The records Android kept from the app when it was last asked. */
    var refused: Set<PhoneRecord>
        get() = recordsOf("refused")
        private set(s) = v.put("refused", s.joinToString("\n") { it.engine })

    /** Notes which of the [asked] records Android [granted]. Either way the person has answered a server that wants them. */
    fun answered(asked: Set<PhoneRecord>, granted: Set<PhoneRecord>) {
        allowed = allowed - asked + granted
        refused = refused + asked - granted
        askedRecords = askedRecords - asked
    }

    /** The records a server put into the backup that wait for the person to allow them. */
    var askedRecords: Set<PhoneRecord>
        get() = recordsOf("asked.records")
        set(s) = v.put("asked.records", s.joinToString("\n") { it.engine })

    /** The folders a server put into the backup that wait until the app may read files. */
    var askedFolders: Set<String>
        get() = packages("asked.folders")
        set(s) = v.put("asked.folders", s.joinToString("\n"))

    /** Takes out again what a server put into the backup and still waits, once that server may not change anything any more. */
    fun dropAsked() {
        records = records - askedRecords
        askedFolders = emptySet()
    }

    /** The records a backup takes along on an engine that says [status]. */
    fun recordsFor(status: AndroidStatus): Set<PhoneRecord> = when {
        status.root -> records
        status.records -> records intersect allowed
        else -> emptySet()
    }

    /** Those of [recordsFor] that a backup also reads from accounts. */
    fun accountsFor(status: AndroidStatus): Set<PhoneRecord> = recordsFor(status) intersect accounts

    /** The switch of [record], with what Android has [granted] the app. With root Android is not asked. */
    fun switchOf(record: PhoneRecord, root: Boolean, granted: Set<PhoneRecord>): RecordSwitch {
        val reachable = root || record in granted
        return RecordSwitch(on = reachable && record in records, refused = !reachable && record in allowed + refused)
    }

    var lastRun: Long
        get() = v.text("lastRun", "0").toLong()
        set(t) = v.put("lastRun", t.toString())

    /** The kinds of notices the person wants to get. */
    var notices: Set<NoticeKind>
        get() = NoticeKind.entries.filter { v.flag("notice.${it.channel}", true) }.toSet()
        set(chosen) = NoticeKind.entries.forEach { v.put("notice.${it.channel}", it in chosen) }

    /** The warning about the backups that was shown last, empty when all is well. */
    var warned: String
        get() = v.text("warned")
        set(alarm) = v.put("warned", alarm)

    /** The check with damaged backups that was told last, empty while they are whole. */
    var damageTold: String
        get() = v.text("damageTold")
        set(check) = v.put("damageTold", check)

    /** Since when the phone waits for its first backup, or 0 when nobody looked yet. */
    var waitingSince: Long
        get() = v.text("waitingSince", "0").toLong()
        set(t) = v.put("waitingSince", t.toString())

    /** What the last restore could not bring back, until the person has closed the window that says so. */
    var restoreProblem: String
        get() = v.text("restoreProblem")
        set(s) = v.put("restoreProblem", s)

    /** Whether the last restore stood in for the SMS app, until the person has closed the window that says it is over. */
    var smsBack: Boolean
        get() = v.flag("smsBack")
        set(on) = v.put("smsBack", on)

    /** What the move that just ended could not bring back, or null when none waits to be seen. */
    var moveEnded: List<String>?
        get() = if (v.flag("move.ended")) v.text("move.left").lines().filter { it.isNotEmpty() } else null
        set(left) {
            v.put("move.left", left.orEmpty().joinToString("\n"))
            v.put("move.ended", left != null)
        }

    /** The notices the person closed, which stay away until they are asked for again. */
    var dismissed: Set<String>
        get() = v.text("dismissed").split('\n').filter { it.isNotEmpty() }.toSet()
        set(s) = v.put("dismissed", s.joinToString("\n"))

    /** The release whose news the person saw last. */
    var newsSeen: String
        get() = v.text("newsSeen")
        set(version) = v.put("newsSeen", version)

    /** Nothing is new to someone who sets the app up, so a fresh install counts its own release as seen. */
    fun beginNews(running: String) {
        if (!welcomed) newsSeen = running
    }

    fun newsWaits(running: String): Boolean = newsSeen != running

    var lockAfter: LockAfter
        get() = LockAfter(
            v.text("lock.after").takeIf { it in LockAfter.CHOICES } ?: "1",
            v.number("lock.count", 10).coerceAtLeast(1),
            v.flag("lock.hours"),
        )
        set(l) {
            v.put("lock.after", l.choice)
            v.put("lock.count", l.count)
            v.put("lock.hours", l.hours)
        }

    var lockBiometrics: Boolean
        get() = v.flag("lock.bio", true)
        set(on) = v.put("lock.bio", on)

    var look: Look
        get() {
            val std = Look()
            fun colour(key: String, default: String) = v.text(key, default).takeIf { it.isEmpty() || isHex(it) } ?: default
            return Look(
                toneStrength = v.one("look.tone", std.toneStrength),
                shape = v.one("look.shape", std.shape),
                motion = v.one("look.motion", std.motion),
                light = v.one("look.light", std.light),
                glyphs = v.one("look.glyphs", std.glyphs),
                layout = v.one("look.layout", std.layout),
                density = v.one("look.density", std.density),
                lockScene = GlimSignInScene.of(v.text("look.lockScene")),
                buttons = v.one("look.buttons", std.buttons),
                tabs = v.one("look.tabs", std.tabs),
                accent = colour("look.accent", std.accent),
                tone = colour("look.toneColour", std.tone),
                rainbow = v.flag("look.rainbow"),
                disco = v.flag("look.disco"),
                reactive = v.flag("look.reactive"),
                rotate = v.flag("look.rotate"),
                palette = v.text("look.palette").split(',').takeIf { it.size == std.palette.size && it.all(::isHex) } ?: std.palette,
            )
        }
        set(l) {
            v.put("look.tone", l.toneStrength.name)
            v.put("look.shape", l.shape.name)
            v.put("look.motion", l.motion.name)
            v.put("look.light", l.light.name)
            v.put("look.glyphs", l.glyphs.name)
            v.put("look.layout", l.layout.name)
            v.put("look.density", l.density.name)
            v.put("look.lockScene", l.lockScene.id)
            v.put("look.buttons", l.buttons.name)
            v.put("look.tabs", l.tabs.name)
            v.put("look.accent", l.accent)
            v.put("look.toneColour", l.tone)
            v.put("look.rainbow", l.rainbow)
            v.put("look.disco", l.disco)
            v.put("look.reactive", l.reactive)
            v.put("look.rotate", l.rotate)
            v.put("look.palette", l.palette.joinToString(","))
        }

    /** The choices a settings file carries to another phone, as text by key. The place of the backups stays out, since it names this phone's engine. */
    fun snapshot(): Map<String, String> =
        v.all().filterKeys(::carried).mapValues { it.value.toString() }

    /** Takes back what [snapshot] wrote, and ignores every key it does not know or whose value does not fit. */
    fun restore(values: Map<String, String>) {
        for ((k, text) in values) {
            if (!carried(k)) continue
            when {
                k in NUMBERS -> text.toIntOrNull()?.let { v.put(k, it) }
                k in SWITCHES -> text.toBooleanStrictOrNull()?.let { v.put(k, it) }
                else -> v.put(k, text)
            }
        }
    }

    private fun recordsOf(key: String) = PhoneRecord.of(v.text(key).lines())

    private fun packages(key: String) = v.text(key).split('\n').filter { it.isNotEmpty() }.toSet()

    private fun carried(key: String) = key != "sched.template" && CARRIED.any { key == it || key.startsWith("$it.") }

    companion object {
        const val DEFAULT_KEEP = 3
        private fun accountsKey(record: PhoneRecord) = "records.${record.engine}.accounts"

        private val CARRIED = listOf("theme", "keyWritten", "sched", "excluded", "withoutPermissions", "wifi", "records", "notice", "lock", "look")
        private val NUMBERS = setOf("sched.min", "sched.n", "sched.keep", "sched.battery", "lock.count")
        private val SWITCHES = setOf(
            "keyWritten", "wifi", "sched.on", "sched.wifi", "sched.charge", "lock.bio", "lock.hours",
            "look.rainbow", "look.disco", "look.reactive", "look.rotate",
        ) + PhoneRecord.entries.flatMap { listOf("records.${it.engine}", accountsKey(it)) } + NoticeKind.entries.map { "notice.${it.channel}" }
    }
}

/** The entry of [E] stored by its name, or [default] for any other text. */
private inline fun <reified E : Enum<E>> Values.one(key: String, default: E): E {
    val name = text(key)
    return enumValues<E>().firstOrNull { it.name == name } ?: default
}
