package bombvault.halleluja.design.model

import bombvault.halleluja.design.engine.AppEntry
import bombvault.halleluja.design.engine.EngineApi
import bombvault.halleluja.design.engine.EngineRefused
import bombvault.halleluja.design.engine.Run
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.withContext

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
    val media: MediaStats = MediaStats(),
    val folders: List<FolderStats> = emptyList(),
    val wifiSaved: Int = 0,
    /** The file sets whose backup runs now. */
    val filesRunning: List<String> = emptyList(),
)

/** What Sichern shows: the card, the apps and the run in progress. */
class BackupModel(private val api: EngineApi, private val store: PhoneStore, private val files: FilesModel? = null) {
    private val ui = MutableStateFlow(BackupUi(excluded = store.excluded))
    val state: StateFlow<BackupUi> = ui

    suspend fun refresh() {
        try {
            val status = api.status()
            val apps = api.apps().filterNot { it.system }.sortedBy { it.label.lowercase() }
            val last = apps.maxOfOrNull { it.lastBackup } ?: 0
            val filesRunning = try {
                api.filesRunning()
            } catch (_: EngineRefused) {
                emptyList()
            }
            val wifi = try {
                api.wifi().saved
            } catch (_: EngineRefused) {
                ui.value.wifiSaved
            }
            val hero = heroOf(
                storageChosen = store.storage != null,
                accessAllowed = status.root || status.shizuku || status.storageAccess,
                run = status.run,
                lastBackup = last,
                lastFailed = !status.run.running && status.run.errors.isNotEmpty(),
                filesRunning = filesRunning.isNotEmpty(),
            )
            ui.update { it.copy(hero = hero, run = status.run, apps = apps, lastBackup = last, loaded = true, problem = null, root = status.root, excluded = store.excluded, wifiSaved = wifi, filesRunning = filesRunning) }
        } catch (e: EngineRefused) {
            ui.update { it.copy(problem = e.message, loaded = true, hero = if (store.storage == null) Hero.NoStorage else it.hero) }
        }
    }

    fun toggle(pkg: String) = ui.update { it.copy(selected = if (pkg in it.selected) it.selected - pkg else it.selected + pkg) }

    fun selectAll(on: Boolean) = ui.update { it.copy(selected = if (on) it.apps.map { a -> a.packageName }.toSet() else emptySet()) }

    fun clearSelection() = ui.update { it.copy(selected = emptySet()) }

    /** Reads what the photo and file groups hold, which walks the folders and so runs off the main thread. */
    suspend fun scanFiles() {
        val f = files ?: return
        val (media, folders) = withContext(Dispatchers.IO) { f.media() to f.folders() }
        ui.update { it.copy(media = media, folders = folders) }
    }

    /** Backs up every app that is not left out, with the permissions of each when [perms] is set. */
    suspend fun backupAll(apps: Boolean = true, perms: Boolean = false) {
        val parts = (if (apps) (if (ui.value.root) ROOT_PARTS else listOf("apk")) else emptyList()) + if (perms) listOf("perms") else emptyList()
        start(ui.value.apps.map { it.packageName }.filterNot { it in store.excluded }, parts)
    }

    /** Backs up the photos and videos, and the folders, as file sets the engine creates when they are new. */
    suspend fun backupFiles(media: Boolean, folders: Boolean) {
        val f = files ?: return
        val wanted = buildList {
            if (media) {
                add(f.photoSet())
                add(f.videoSet())
            }
            if (folders) ui.value.folders.forEach { add(f.folderSet(it)) }
        }
        if (wanted.isEmpty()) return
        try {
            api.backupFileSets(f.ensure(wanted, store.storage?.repo ?: "").map { it.id })
            store.lastRun = System.currentTimeMillis() / 1000
        } catch (e: EngineRefused) {
            ui.update { it.copy(problem = e.message) }
        }
        refresh()
    }

    /** Stops what runs: the apps after the one they are on, and each file set at once. */
    suspend fun cancel() {
        try {
            if (ui.value.run.running) api.cancel()
            ui.value.filesRunning.forEach { api.cancelFileSet(it) }
        } catch (e: EngineRefused) {
            ui.update { it.copy(problem = e.message) }
        }
        refresh()
    }

    suspend fun backupSelected() {
        val picked = ui.value.selected.toList()
        clearSelection()
        start(picked, if (ui.value.root) ROOT_PARTS else listOf("apk"))
    }

    /** Takes the selected apps out of the backup, or puts them back when all of them were out. */
    fun excludeSelected() {
        val picked = ui.value.selected
        val allOut = picked.all { it in store.excluded }
        store.excluded = if (allOut) store.excluded - picked else store.excluded + picked
        ui.update { it.copy(excluded = store.excluded, selected = emptySet()) }
    }

    private suspend fun start(packages: List<String>, parts: List<String>) {
        if (packages.isEmpty() || parts.isEmpty()) return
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
