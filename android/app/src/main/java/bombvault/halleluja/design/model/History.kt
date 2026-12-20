package bombvault.halleluja.design.model

import bombvault.halleluja.design.engine.EngineRun
import java.time.Instant
import java.time.LocalDate
import java.time.ZoneId

/** What happened to the backups at [at]. */
sealed interface Happened {
    val at: Long

    /** The backup at [index] of the list it came from. */
    data class Backup(override val at: Long, val index: Int, val run: BackupRun) : Happened

    data class BackupFailed(override val at: Long, val target: String, val error: String) : Happened

    data class Restore(override val at: Long, val target: String, val bytes: Long, val ok: Boolean) : Happened

    data class ServerFailed(override val at: Long, val server: String, val job: String) : Happened
}

/** Everything that happened by day, the newest first. A backup that worked shows as its state and not a second time as a run. */
fun history(backups: List<BackupRun>, runs: List<EngineRun>, servers: Map<String, ServerView>, zone: ZoneId): Map<LocalDate, List<Happened>> {
    val done = runs.filter { !it.running }
    val all = backups.mapIndexed { i, run -> Happened.Backup(run.at, i, run) } +
        done.filter { it.kind == "restore" }.map { Happened.Restore(it.startedAt, it.target, it.bytes, it.ok) } +
        done.filter { it.kind == "backup" && !it.ok }.map { Happened.BackupFailed(it.startedAt, it.target, it.error) } +
        servers.flatMap { (name, view) -> view.runs.filter { !it.ok }.map { Happened.ServerFailed(it.at, name, it.name) } }
    return all.sortedByDescending { it.at }.groupBy { Instant.ofEpochSecond(it.at).atZone(zone).toLocalDate() }
}
