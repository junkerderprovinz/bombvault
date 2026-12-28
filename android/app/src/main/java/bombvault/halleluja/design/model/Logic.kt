package bombvault.halleluja.design.model

import bombvault.halleluja.design.engine.AppVersion
import bombvault.halleluja.design.engine.EngineApi
import bombvault.halleluja.design.engine.PhoneRun
import bombvault.halleluja.design.engine.Run
import java.text.NumberFormat
import java.util.Locale

/** What the card at the top of the overview shows. */
enum class Hero { NoStorage, NoAccess, Running, Failed, Empty, Done }

fun heroOf(storageChosen: Boolean, accessAllowed: Boolean, run: Run, lastBackup: Long, lastFailed: Boolean, filesRunning: Boolean = false): Hero = when {
    !storageChosen -> Hero.NoStorage
    !accessAllowed -> Hero.NoAccess
    (run.running && run.kind == "backup") || filesRunning -> Hero.Running
    lastFailed -> Hero.Failed
    lastBackup == 0L -> Hero.Empty
    else -> Hero.Done
}

private const val JUST_NOW_S = 600L

/** Whether the [last] backup ended so short ago that its end is news. */
fun justBackedUp(last: Long, now: Long): Boolean = last > 0 && now - last < JUST_NOW_S

/**
 * The newest of the backups of apps and folders, or of the records and networks of a phone that backs up nothing else. An app that has left
 * the phone since is not among [held], but its [run] is still noted.
 */
suspend fun EngineApi.lastBackupAt(held: List<Long>, run: PhoneRun?): Long {
    val last = held.maxOrNull()?.takeIf { it > 0 } ?: allVersions().maxOfOrNull { it.at } ?: 0
    return if (last > 0 && run?.ok == true) maxOf(last, run.finishedAt) else last
}

/** The newest backup that is over. */
fun List<PhoneRun>.lastBackup(): PhoneRun? = firstOrNull { it.kind == "backup" && !it.running }

/** Whether the newest backup that ended by itself failed. The engine forgets its errors when it restarts, and the runs keep them. */
fun List<PhoneRun>.lastBackupFailed(): Boolean = filter { it.status != "cancelled" }.lastBackup()?.ok == false

fun Run.percent(): Int = if (total <= 0) 0 else (done * 100 / total).coerceIn(0, 100)

/** A folder as one backup holds it. */
data class FolderStand(val setId: String, val set: String, val path: String, val snapshotId: String, val at: Long, val bytes: Long, val protected: Boolean = false) {
    val name: String get() = path.substringAfterLast('/')
}

/** The phone as it was at [at]: the newest version of every app and folder up to then, whatever run wrote it. What it wrote itself starts at [from]. */
class BackupRun(
    val at: Long,
    val versions: List<AppVersion>,
    val folders: List<FolderStand> = emptyList(),
    val protected: Boolean = false,
    /** How the backup went and who started it, or null for one older than the engine's notes. */
    val by: PhoneRun? = null,
    private val from: Long = 0,
    /** The newest backup of each record of the phone and of its networks up to then. */
    private val ofPhone: List<AppVersion> = emptyList(),
) {
    val ownVersions: List<AppVersion> get() = (versions + ofPhone).filter { it.at >= from }
    val ownFolders: List<FolderStand> get() = folders.filter { it.at >= from }

    val packages: List<String> = versions.map { it.packageName }.distinct()
    val bytes: Long get() = (versions + ofPhone).sumOf { it.bytes } + folders.sumOf { it.bytes }

    /** The size of what the run wrote itself, or null when nothing of it is known. The engine notes no size for a run that was cut off. */
    val saved: Long? get() = by?.bytes?.takeIf { it > 0 } ?: (ownVersions.sumOf { it.bytes } + ownFolders.sumOf { it.bytes }).takeIf { it > 0 }

    /** The release of an app this backup holds, empty when unknown. */
    fun versionOf(packageName: String): String = versions.filter { it.packageName == packageName }.maxByOrNull { it.versionCode }?.versionName ?: ""

    fun bytesOf(packageName: String): Long = versions.filter { it.packageName == packageName }.sumOf { it.bytes }
}

// Without a note of the run, its parts are known by lying within minutes of each other.
private const val RUN_GAP_S = 600L

/** Finds the backups behind the versions and snapshots, and returns the state after each, the newest first. [ofPhone] are the records and networks. */
fun backupRuns(
    byApp: Map<String, List<AppVersion>>, folders: List<FolderStand> = emptyList(), noted: List<PhoneRun> = emptyList(), ofPhone: List<AppVersion> = emptyList(),
): List<BackupRun> {
    val versions = byApp.values.flatten()
    val backups = noted.filter { it.kind == "backup" }
    val ends = mutableListOf<Pair<LongRange, PhoneRun?>>()
    for (at in ((versions + ofPhone).map { it.at } + folders.map { it.at }).sorted()) {
        val by = backups.firstOrNull { it.covers(at) }
        val last = ends.lastOrNull()
        if (last != null && last.second == by && (by != null || at - last.first.last <= RUN_GAP_S)) ends[ends.lastIndex] = last.first.first..at to by else ends += at..at to by
    }
    return ends.reversed().map { (run, by) ->
        BackupRun(
            at = run.last,
            versions = versions.newestAt(run.last),
            folders = folders.filter { it.at <= run.last }.groupBy { it.setId }.map { (_, all) -> all.maxBy { it.at } }.sortedBy { it.name.lowercase() },
            protected = (versions + ofPhone).any { it.at in run && it.protected } || folders.any { it.at in run && it.protected },
            by = by,
            from = run.first,
            ofPhone = ofPhone.newestAt(run.last),
        )
    }
}

private fun List<AppVersion>.newestAt(at: Long): List<AppVersion> =
    filter { it.at <= at }.groupBy { it.packageName to it.part }.map { (_, all) -> all.maxBy { it.at } }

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
    val number = NumberFormat.getInstance(locale).apply { maximumFractionDigits = if (value >= 100) 0 else 1 }
    return "${number.format(value)} ${units[unit]}"
}
