package bombvault.halleluja.design.model

import bombvault.halleluja.design.SettingsBackup
import bombvault.halleluja.design.SettingsFile
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import java.security.MessageDigest
import java.time.Instant
import java.time.LocalDateTime
import java.time.LocalTime
import java.time.ZoneId
import java.time.ZoneOffset
import java.time.format.DateTimeFormatter
import java.time.format.DateTimeParseException

/** When the phone saves a copy of its settings file on its own. [minutes] is the time of day. */
data class CopyPlan(
    val on: Boolean = true,
    val everyDays: Int = 1,
    val minutes: Int = 180,
    val keep: Int = 7,
    /** Whether the pairing's secrets go in once a password locks the copies. */
    val credentials: Boolean = true,
)

/** The folder the copies go to, which another install of the app may use too. */
interface CopyShelf {
    fun names(): List<String>
    fun write(name: String, text: String)
    fun delete(name: String)
}

/** The password that locks the copies and the export, kept on the phone. */
interface PasswordKeep {
    fun read(): CharArray?
    fun write(password: CharArray?)
}

/**
 * A copy is named after the moment it was made, in UTC, so the names sort by
 * time and an export saved by hand is never taken for one.
 */
object CopyNames {
    private const val PREFIX = "bombvault-auto-"
    private const val EXT = ".json"
    private const val STAMP_LEN = 15
    private val stamp = DateTimeFormatter.ofPattern("yyyyMMdd-HHmmss").withZone(ZoneOffset.UTC)

    fun of(at: Instant): String = PREFIX + stamp.format(at) + EXT

    fun made(name: String): Instant? {
        if (!name.startsWith(PREFIX) || !name.endsWith(EXT)) return null
        val at = name.substring(PREFIX.length, name.length - EXT.length)
        if (at.length != STAMP_LEN) return null
        return try {
            LocalDateTime.parse(at, stamp).toInstant(ZoneOffset.UTC)
        } catch (_: DateTimeParseException) {
            null
        }
    }
}

/**
 * When the next copy is due: the set days after the newest, or after a later
 * look that found nothing changed, at the set time. Null is due at once. A
 * copy dated ahead of the clock was made while it ran fast and does not count.
 */
fun copyDue(newest: Instant?, checked: Instant?, now: Instant, plan: CopyPlan, zone: ZoneId): Instant? {
    val last = listOfNotNull(newest, checked).filter { !it.isAfter(now) }.maxOrNull() ?: return null
    return last.atZone(zone).toLocalDate().plusDays(plan.everyDays.toLong()).atTime(clock(plan.minutes)).atZone(zone).toInstant()
}

/** The next copy as the card shows it: past times move on to the next day. */
fun nextCopy(newest: Instant?, plan: CopyPlan, now: Instant, zone: ZoneId): Instant {
    var day = (newest ?: now).atZone(zone).toLocalDate()
    if (newest != null) day = day.plusDays(plan.everyDays.toLong())
    var next = day.atTime(clock(plan.minutes)).atZone(zone).toInstant()
    while (!next.isAfter(now)) {
        day = day.plusDays(1)
        next = day.atTime(clock(plan.minutes)).atZone(zone).toInstant()
    }
    return next
}

/**
 * The copies to remove so that [keep] are left. Files of any other name stay,
 * and so does the one just [written], which sorts below the others when they
 * were made while the clock ran ahead.
 */
fun surplusCopies(names: List<String>, keep: Int, written: String): List<String> =
    names.filter { it != written && CopyNames.made(it) != null }
        .sortedByDescending { CopyNames.made(it) }
        .drop((keep - 1).coerceAtLeast(0))

/** Starts an export, which the stored password locks when there is one, so only an export without it asks for a password of its own. */
fun startExport(locked: Boolean, ask: () -> Unit, save: () -> Unit) = if (locked) save() else ask()

private fun clock(minutes: Int) = LocalTime.of(minutes / 60 % 24, minutes % 60)

/** What the card shows: the plan, the copies there, newest first, and what went wrong last. */
data class CopiesView(
    val plan: CopyPlan = CopyPlan(),
    val made: List<Instant> = emptyList(),
    val locked: Boolean = false,
    /** The folder the person picked, empty for Download/BombVault. */
    val folder: String = "",
    val failed: String? = null,
    /** When the next copy is due, null while the switch is off. */
    val next: Instant? = null,
)

/** Keeps the automatic copies of the settings file and the password they and the export are locked with. */
class CopiesModel(
    private val values: Values,
    private val shelf: (folder: String) -> CopyShelf,
    private val settings: () -> SettingsBackup,
    private val secrets: () -> Map<String, String>,
    private val password: PasswordKeep,
    private val app: String,
    private val zone: () -> ZoneId = ZoneId::systemDefault,
    private val clock: () -> Instant = Instant::now,
) {
    private val view = MutableStateFlow(CopiesView())
    val state: StateFlow<CopiesView> = view

    private val plan: CopyPlan
        get() = CopyPlan(
            values.flag(ON, true),
            values.number(DAYS, 1),
            values.number(MINUTES, 180),
            values.number(KEEP, 7),
            values.flag(CREDENTIALS, true),
        )

    private val folder get() = values.text(FOLDER)

    /** The copies this install wrote, or the last one where a release before kept no list. */
    private var written: Set<String>
        get() = values.text(WRITTEN).ifEmpty { values.text(PRINT).substringBefore(' ') }.split('\n').filter { it.isNotEmpty() }.toSet()
        set(names) = values.put(WRITTEN, names.joinToString("\n"))

    private fun CopyShelf.own(): List<String> = written.let { own -> names().filter { it in own } }

    init {
        refresh()
    }

    fun setPlan(next: CopyPlan) {
        values.put(ON, next.on)
        values.put(DAYS, next.everyDays.coerceAtLeast(1))
        values.put(MINUTES, next.minutes)
        values.put(KEEP, next.keep.coerceAtLeast(1))
        values.put(CREDENTIALS, next.credentials)
        refresh()
    }

    /** Sends the copies to [uri], or back to Download/BombVault when it is empty, and shows them under [name]. */
    fun setFolder(uri: String, name: String) {
        values.put(FOLDER, uri)
        values.put(FOLDER_NAME, name)
        refresh()
    }

    /** Locks the copies and the export with [next], or leaves them open when it is null. */
    fun setPassword(next: String?) {
        password.write(next?.toCharArray())
        // A copy under the new lock is due even when nothing else changed.
        values.put(PRINT, "")
        refresh()
    }

    /**
     * The settings file as the export saves it: locked with the stored password,
     * or else with [typed], which then takes the logins along. Empty leaves it open.
     */
    fun export(typed: String = ""): String {
        if (password.read() != null || typed.isEmpty()) return build()
        return SettingsFile.build(settings(), secrets(), typed.toCharArray(), true, SettingsFile.Origin(clock().epochSecond, app))
    }

    /**
     * Writes a copy when one is due and something changed since the newest,
     * and returns whether it wrote one. The folder is only read once the copies
     * it held last time say one is due, since the engine's service asks often.
     */
    @Synchronized
    fun runIfDue(): Boolean {
        val now = clock()
        val plan = plan
        if (!plan.on) return false
        val failedAt = values.text(FAILED_AT).toLongOrNull()
        if (failedAt != null && now.epochSecond - failedAt < RETRY_S) return false
        if (!due(view.value.made.firstOrNull(), now, plan)) return false
        val wrote = try {
            write(now, plan).also {
                values.put(FAILED_AT, "")
                values.put(ERROR, "")
            }
        } catch (e: Exception) {
            values.put(FAILED_AT, now.epochSecond.toString())
            values.put(ERROR, e.message ?: e.javaClass.simpleName)
            false
        }
        refresh()
        return wrote
    }

    private fun due(newest: Instant?, now: Instant, plan: CopyPlan): Boolean {
        val due = copyDue(newest, values.text(CHECKED).toLongOrNull()?.let(Instant::ofEpochSecond), now, plan, zone())
        return due == null || !now.isBefore(due)
    }

    private fun write(now: Instant, plan: CopyPlan): Boolean {
        val shelf = shelf(folder)
        val newest = shelf.own().mapNotNull(CopyNames::made).maxOrNull()
        if (!due(newest, now, plan)) return false
        val print = fingerprint(plan)
        val (printedName, printed) = values.text(PRINT).split(' ', limit = 2).let { it[0] to it.getOrElse(1) { "" } }
        if (printed == print && newest != null && CopyNames.of(newest) == printedName) {
            values.put(CHECKED, now.epochSecond.toString())
            return false
        }
        val name = CopyNames.of(now)
        shelf.write(name, build(now))
        values.put(PRINT, "$name $print")
        written = written + name
        val surplus = surplusCopies(shelf.own(), plan.keep, name)
        surplus.forEach(shelf::delete)
        written = written - surplus.toSet()
        return true
    }

    /** Reads the copies in the folder again. */
    fun refresh() {
        val plan = plan
        val made = try {
            shelf(folder).own().mapNotNull(CopyNames::made).sortedDescending()
        } catch (_: Exception) {
            emptyList()
        }
        val now = clock()
        val checked = values.text(CHECKED).toLongOrNull()?.let(Instant::ofEpochSecond)
        val next = if (!plan.on) null else copyDue(made.firstOrNull(), checked, now, plan, zone())?.takeIf { it.isAfter(now) } ?: nextCopy(made.firstOrNull(), plan, now, zone())
        view.value = CopiesView(plan, made, password.read() != null, values.text(FOLDER_NAME), values.text(ERROR).ifEmpty { null }, next)
    }

    private fun build(at: Instant = clock()): String {
        val plan = plan
        val locked = password.read()
        return SettingsFile.build(settings(), if (locked != null && plan.credentials) secrets() else emptyMap(), locked, plan.credentials, SettingsFile.Origin(at.epochSecond, app))
    }

    // A locked file differs on every write, so what goes in is compared instead.
    private fun fingerprint(plan: CopyPlan): String {
        val locked = password.read() != null
        val carried = if (locked && plan.credentials) secrets().toSortedMap().toString() else ""
        val plain = SettingsFile.build(settings(), emptyMap(), null)
        val digest = MessageDigest.getInstance("SHA-256").digest("$plain|$locked|$carried".toByteArray())
        return digest.joinToString("") { "%02x".format(it) }
    }

    private companion object {
        const val ON = "copies.on"
        const val DAYS = "copies.days"
        const val MINUTES = "copies.min"
        const val KEEP = "copies.keep"
        const val CREDENTIALS = "copies.creds"
        const val FOLDER = "copies.folder"
        const val FOLDER_NAME = "copies.folderName"
        const val CHECKED = "copies.checked"
        const val PRINT = "copies.print"
        const val WRITTEN = "copies.written"
        const val FAILED_AT = "copies.failedAt"
        const val ERROR = "copies.error"
        const val RETRY_S = 60 * 60L
    }
}
