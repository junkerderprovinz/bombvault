package bombvault.halleluja.design.model

import bombvault.halleluja.design.engine.CleanupJob
import bombvault.halleluja.design.engine.EngineApi
import bombvault.halleluja.design.engine.EngineRefused
import bombvault.halleluja.design.engine.PhoneBackup
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.update

/** A backup run the clean-up offers. [ids] leaves out what is still the newest backup of an app or a folder. */
data class CleanupOffer(val at: Long, val ids: List<String>, val frees: Long, val apps: Int, val sets: List<String>)

/** An app in the backup that is gone from the phone. [ids] leaves out its newest backup, which the engine keeps. */
data class RemovedApp(val packageName: String, val ids: List<String>, val frees: Long)

enum class CleanupProblem { HasToStay, ListIsOld, AppendOnly, Busy, Other }

data class CleanupUi(
    val phase: Phase = Phase.Loading,
    val offers: List<CleanupOffer> = emptyList(),
    /** The [CleanupOffer.at] of the chosen runs. */
    val chosen: Set<Long> = emptySet(),
    /** The apps whose older backups go, in the clean-up for removed apps. */
    val removed: List<RemovedApp> = emptyList(),
    val job: CleanupJob = CleanupJob(),
    val problem: CleanupProblem? = null,
    /** The engine's own words behind [problem]. */
    val detail: String = "",
) {
    enum class Phase { Loading, Choose, Running, Done, Failed }

    private val picked get() = offers.filter { it.at in chosen }

    /** About how much the chosen backups free, going by what each of them wrote. */
    val frees: Long get() = picked.sumOf { it.frees } + removed.sumOf { it.frees }

    /** The backups that go when the clean-up starts. */
    val ids: List<String> get() = picked.flatMap { it.ids } + removed.flatMap { it.ids }
}

// What the engine writes within this span of each other belongs to one run.
private const val RUN_GAP_S = 600L

/** The runs that may go, the newest first: not the latest run, not a protected one, and no app's only backup. */
fun cleanupOffers(backups: List<PhoneBackup>): List<CleanupOffer> {
    val runs = mutableListOf<MutableList<PhoneBackup>>()
    for (b in backups.sortedByDescending { it.at }) {
        val last = runs.lastOrNull()
        if (last != null && last.last().at - b.at <= RUN_GAP_S) last += b else runs += mutableListOf(b)
    }
    return runs.drop(1).filter { run -> run.none { it.protected } }.mapNotNull { run ->
        val spare = run.filterNot { it.newest }
        if (spare.isEmpty()) return@mapNotNull null
        CleanupOffer(
            at = run.first().at,
            ids = spare.map { it.id },
            frees = spare.sumOf { it.added },
            apps = spare.map { it.packageName }.filter { it.isNotEmpty() }.distinct().size,
            sets = spare.map { it.set }.filter { it.isNotEmpty() }.distinct(),
        )
    }
}

/** The apps in [backups] that are not [installed], each with what may go of it. */
fun removedApps(backups: List<PhoneBackup>, installed: Set<String>): List<RemovedApp> =
    backups.filter { it.packageName.isNotEmpty() && it.packageName !in installed && !it.newest && !it.protected }
        .groupBy { it.packageName }
        .map { (name, old) -> RemovedApp(name, old.map { it.id }, old.sumOf { it.added }) }
        .sortedBy { it.packageName }

/** Frees room in the chosen place by deleting old backups. */
class CleanupModel(
    private val api: EngineApi,
    private val store: PhoneStore,
    private val room: StorageRoomModel,
    private val pollMs: Long = 1000,
) {
    private val ui = MutableStateFlow(CleanupUi())
    val state: StateFlow<CleanupUi> = ui

    private val repo get() = store.storage?.repo ?: ""

    /** Lists what may go and chooses all but the [KEEP] newest of it, or follows a clean-up that is under way. */
    suspend fun open() = open {
        val offers = cleanupOffers(api.phoneBackups(repo))
        CleanupUi(CleanupUi.Phase.Choose, offers, offers.drop(KEEP).map { it.at }.toSet())
    }

    /** Lists the apps that are gone from the phone, or follows a clean-up that is under way. */
    suspend fun openRemoved() = open {
        val installed = api.apps().map { it.packageName }.toSet()
        CleanupUi(CleanupUi.Phase.Choose, removed = removedApps(api.phoneBackups(repo), installed))
    }

    private suspend fun open(read: suspend () -> CleanupUi) {
        ui.value = CleanupUi()
        try {
            if (api.cleanup().running) return watch()
            ui.value = read()
        } catch (e: EngineRefused) {
            fail(e)
        }
    }

    fun toggle(at: Long) = ui.update { it.copy(chosen = if (at in it.chosen) it.chosen - at else it.chosen + at) }

    /** Deletes the chosen backups and returns once that ended. Deleting is final, so the screen asks before it. */
    suspend fun start() {
        val ids = ui.value.ids
        if (ids.isEmpty() || ui.value.phase != CleanupUi.Phase.Choose) return
        ui.update { it.copy(phase = CleanupUi.Phase.Running, job = CleanupJob(running = true), problem = null) }
        try {
            api.startCleanup(repo, ids)
            watch()
        } catch (e: EngineRefused) {
            fail(e)
        }
    }

    private suspend fun watch() {
        while (true) {
            val job = api.cleanup()
            if (!job.running) {
                val failed = job.error.isNotEmpty()
                ui.update {
                    it.copy(
                        phase = if (failed) CleanupUi.Phase.Failed else CleanupUi.Phase.Done,
                        job = job,
                        problem = if (failed) CleanupProblem.Other else null,
                        detail = job.error,
                    )
                }
                return room.refresh()
            }
            ui.update { it.copy(phase = CleanupUi.Phase.Running, job = job) }
            delay(pollMs)
        }
    }

    private fun fail(e: EngineRefused) {
        val problem = when (e.code) {
            "cleanup-protected", "cleanup-newest" -> CleanupProblem.HasToStay
            "cleanup-unknown", "cleanup-empty" -> CleanupProblem.ListIsOld
            "cleanup-append-only" -> CleanupProblem.AppendOnly
            "domain-busy" -> CleanupProblem.Busy
            else -> CleanupProblem.Other
        }
        ui.update { it.copy(phase = CleanupUi.Phase.Failed, problem = problem, detail = e.message ?: "") }
    }

    private companion object {
        /** How many of the offered runs stay unchosen at first. */
        const val KEEP = 3
    }
}
