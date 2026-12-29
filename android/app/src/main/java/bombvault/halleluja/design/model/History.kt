package bombvault.halleluja.design.model

import bombvault.halleluja.design.engine.EngineRun
import bombvault.halleluja.design.engine.Failure
import bombvault.halleluja.design.engine.PhoneRun
import java.time.Instant
import java.time.LocalDate
import java.time.ZoneId

/** What happened to the backups at [at]. */
sealed interface Happened {
    val at: Long

    data class Backup(override val at: Long, val run: BackupRun) : Happened

    /** A backup that left nothing behind. [target] is empty when it was about more than one thing. */
    data class BackupFailed(override val at: Long, val target: String, val failure: Failure?) : Happened

    /** A backup that worked and found nothing to save, such as the calls of a phone without any. */
    data class BackupEmpty(override val at: Long, val run: PhoneRun) : Happened

    /** [target] names the one thing that came back and is empty for several [apps]. */
    data class Restore(override val at: Long, val target: String, val bytes: Long, val ok: Boolean, val apps: Int = 0) : Happened

    data class ServerFailed(override val at: Long, val server: String, val job: String) : Happened
}

/** Everything that happened by day, the newest first. A backup that worked shows as its state and not a second time as a run. */
fun history(
    backups: List<BackupRun>,
    runs: List<EngineRun>,
    servers: Map<String, ServerView>,
    zone: ZoneId,
    phone: List<PhoneRun> = emptyList(),
): Map<LocalDate, List<Happened>> {
    val done = runs.filter { r -> !r.running && phone.none { it.kind == r.kind && it.covers(r.startedAt) } }
    val own = phone.filter { !it.running }
    val all = backups.map { Happened.Backup(it.at, it) } +
        own.filter { it.kind == "restore" }.map { Happened.Restore(it.startedAt, it.subject, it.bytes, it.ok, it.apps) } +
        own.filter { p -> p.kind == "backup" && p.status == "failed" && backups.none { it.by?.id == p.id } }
            .map { Happened.BackupFailed(it.startedAt, it.subject, it.failure) } +
        own.filter { p -> p.kind == "backup" && p.ok && p.bytes == 0L && backups.none { it.by?.id == p.id } }.map { Happened.BackupEmpty(it.startedAt, it) } +
        done.filter { it.kind == "restore" }.map { Happened.Restore(it.startedAt, it.target, it.bytes, it.ok) } +
        done.filter { it.kind == "backup" && !it.ok }.map { Happened.BackupFailed(it.startedAt, it.target, it.failure) } +
        servers.flatMap { (name, view) -> view.runs.filter { !it.ok }.map { Happened.ServerFailed(it.at, name, it.name) } }
    return all.sortedByDescending { it.at }.groupBy { Instant.ofEpochSecond(it.at).atZone(zone).toLocalDate() }
}
