package bombvault.halleluja.design.model

import bombvault.halleluja.design.engine.AppVersion
import bombvault.halleluja.design.engine.Run
import java.util.Locale

/** What the card at the top of Sichern shows. */
enum class Hero { NoStorage, NoAccess, Running, Failed, Empty, Done }

fun heroOf(storageChosen: Boolean, accessAllowed: Boolean, run: Run, lastBackup: Long, lastFailed: Boolean, filesRunning: Boolean = false): Hero = when {
    !storageChosen -> Hero.NoStorage
    !accessAllowed -> Hero.NoAccess
    (run.running && run.kind == "backup") || filesRunning -> Hero.Running
    lastFailed -> Hero.Failed
    lastBackup == 0L -> Hero.Empty
    else -> Hero.Done
}

fun Run.percent(): Int = if (total <= 0) 0 else (done * 100 / total).coerceIn(0, 100)

enum class Repeat(val key: String) { Daily("daily"), EveryTwoDays("two"), Weekly("week") }

private fun clock(minutes: Int) = "%02d:%02d".format(minutes / 60, minutes % 60)

/** The schedule in the words the engine's cadences use. */
fun cadenceOf(repeat: Repeat, minutes: Int): String = when (repeat) {
    Repeat.Daily -> "daily ${clock(minutes)}"
    Repeat.EveryTwoDays -> "everyN 2 ${clock(minutes)}"
    Repeat.Weekly -> "weekly Sun ${clock(minutes)}"
}

/** The repeat and the time of a cadence this app wrote, or null for any other. */
fun readCadence(cadence: String): Pair<Repeat, Int>? {
    val p = cadence.trim().split(Regex("\\s+"))
    fun minutes(t: String): Int? = t.split(":").takeIf { it.size == 2 }?.let { (h, m) -> (h.toIntOrNull() ?: return null) * 60 + (m.toIntOrNull() ?: return null) }
    return when {
        p.size == 2 && p[0] == "daily" -> minutes(p[1])?.let { Repeat.Daily to it }
        p.size == 3 && p[0] == "everyN" && p[1] == "2" -> minutes(p[2])?.let { Repeat.EveryTwoDays to it }
        p.size == 3 && p[0] == "weekly" && p[1] == "Sun" -> minutes(p[2])?.let { Repeat.Weekly to it }
        else -> null
    }
}

fun stepTime(minutes: Int, by: Int): Int = (minutes + by + DAY) % DAY

private const val DAY = 24 * 60

/** One backup run: the versions the engine wrote for its apps within a short span. */
class BackupRun(val at: Long, val versions: List<AppVersion>) {
    val packages: List<String> get() = versions.map { it.packageName }.distinct()
    val protected: Boolean get() = versions.any { it.protected }
    val bytes: Long get() = versions.sumOf { it.bytes }
}

// The engine writes the parts of every app of a run within minutes of each other.
private const val RUN_GAP_S = 600L

/** Puts the versions of every app into the runs they came from, the newest run first. */
fun backupRuns(byApp: Map<String, List<AppVersion>>): List<BackupRun> {
    val all = byApp.values.flatten().sortedBy { it.at }
    val runs = mutableListOf<MutableList<AppVersion>>()
    for (v in all) {
        val last = runs.lastOrNull()
        if (last != null && v.at - last.last().at <= RUN_GAP_S) last += v else runs += mutableListOf(v)
    }
    return runs.map { BackupRun(it.last().at, it) }.sortedByDescending { it.at }
}

/** The folder at [path] below the shared storage at [root], as restic is given it. */
fun repoPath(root: String, path: List<String>): String = (listOf(root.trimEnd('/')) + path).joinToString("/")

fun keyGroups(key: String): List<String> = key.chunked(8)

fun sizeText(bytes: Long, locale: Locale): String {
    if (bytes < 1024) return "$bytes B"
    val units = listOf("KB", "MB", "GB", "TB")
    var value = bytes.toDouble()
    var unit = -1
    while (value >= 1024 && unit < units.lastIndex) {
        value /= 1024
        unit++
    }
    return String.format(locale, "%.1f %s", value, units[unit])
}
