package bombvault.halleluja.design.model

import bombvault.halleluja.design.engine.AppEntry
import bombvault.halleluja.design.engine.EngineApi
import bombvault.halleluja.design.engine.EngineRefused
import bombvault.halleluja.design.engine.Run
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.update

data class BackupUi(
    val hero: Hero = Hero.NoStorage,
    val run: Run = Run(),
    val apps: List<AppEntry> = emptyList(),
    val selected: Set<String> = emptySet(),
    val excluded: Set<String> = emptySet(),
    val lastBackup: Long = 0,
    val loaded: Boolean = false,
    /** The engine's own words when it could not be asked. */
    val problem: String? = null,
    val root: Boolean = false,
)

/** What Sichern shows: the card, the apps and the run in progress. */
class BackupModel(private val api: EngineApi, private val store: PhoneStore) {
    private val ui = MutableStateFlow(BackupUi(excluded = store.excluded))
    val state: StateFlow<BackupUi> = ui

    suspend fun refresh() {
        try {
            val status = api.status()
            val apps = api.apps().filterNot { it.system }.sortedBy { it.label.lowercase() }
            val last = apps.maxOfOrNull { it.lastBackup } ?: 0
            val hero = heroOf(
                storageChosen = store.storage != null,
                accessAllowed = status.root || status.shizuku || status.storageAccess,
                run = status.run,
                lastBackup = last,
                lastFailed = !status.run.running && status.run.errors.isNotEmpty(),
            )
            ui.update { it.copy(hero = hero, run = status.run, apps = apps, lastBackup = last, loaded = true, problem = null, root = status.root, excluded = store.excluded) }
        } catch (e: EngineRefused) {
            ui.update { it.copy(problem = e.message, loaded = true, hero = if (store.storage == null) Hero.NoStorage else it.hero) }
        }
    }

    fun toggle(pkg: String) = ui.update { it.copy(selected = if (pkg in it.selected) it.selected - pkg else it.selected + pkg) }

    fun selectAll(on: Boolean) = ui.update { it.copy(selected = if (on) it.apps.map { a -> a.packageName }.toSet() else emptySet()) }

    fun clearSelection() = ui.update { it.copy(selected = emptySet()) }

    /** Backs up every app that is not left out. */
    suspend fun backupAll() = start(ui.value.apps.map { it.packageName }.filterNot { it in store.excluded })

    suspend fun backupSelected() {
        val picked = ui.value.selected.toList()
        clearSelection()
        start(picked)
    }

    /** Takes the selected apps out of the backup, or puts them back when all of them were out. */
    fun excludeSelected() {
        val picked = ui.value.selected
        val allOut = picked.all { it in store.excluded }
        store.excluded = if (allOut) store.excluded - picked else store.excluded + picked
        ui.update { it.copy(excluded = store.excluded, selected = emptySet()) }
    }

    private suspend fun start(packages: List<String>) {
        if (packages.isEmpty()) return
        val parts = if (ui.value.root) ROOT_PARTS else listOf("apk")
        try {
            api.backup(packages, parts, store.storage?.repo ?: "")
            store.lastRun = System.currentTimeMillis() / 1000
        } catch (e: EngineRefused) {
            ui.update { it.copy(problem = e.message) }
        }
        refresh()
    }

    companion object {
        val ROOT_PARTS = listOf("apk", "data", "devdata")
    }
}
