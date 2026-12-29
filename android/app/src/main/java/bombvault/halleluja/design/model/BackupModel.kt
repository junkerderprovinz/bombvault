package bombvault.halleluja.design.model

import bombvault.halleluja.design.engine.AppEntry
import bombvault.halleluja.design.engine.EngineApi
import bombvault.halleluja.design.engine.EngineRefused
import bombvault.halleluja.design.engine.PhoneRun
import bombvault.halleluja.design.engine.Run
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.update

data class BackupUi(
    val hero: Hero = Hero.NoStorage,
    val run: Run = Run(),
    val apps: List<AppEntry> = emptyList(),
    val excluded: Set<String> = emptySet(),
    val withoutPermissions: Set<String> = emptySet(),
    val lastBackup: Long = 0,
    /** When the newest run of any kind ended. */
    val lastEnd: Long = 0,
    /** The last backup that ended, or null before the first. */
    val last: PhoneRun? = null,
    /** The backup that goes on now, once the engine has noted it. */
    val going: PhoneRun? = null,
    val loaded: Boolean = false,
    /** The engine's own words when it could not be asked. */
    val problem: String? = null,
    val root: Boolean = false,
    val folders: List<Folder> = emptyList(),
    val wifiSaved: Int = 0,
    /** The file sets whose backup runs now. */
    val filesRunning: List<String> = emptyList(),
) {
    val picked: List<AppEntry> get() = apps.filter { it.packageName !in excluded }

    /** The apps of the backup that were never backed up. */
    val missing: List<AppEntry> get() = picked.filter { it.lastBackup == 0L }

    /** The apps that changed since their last backup. A restore sets the time of the update too, but not the release. */
    val updated: List<AppEntry> get() = picked.filter { it.lastBackup in 1..<it.updatedAt && (it.backupVersionCode == 0L || it.backupVersionCode != it.versionCode) }
}

/** What Sichern shows: the apps, the folders and the run in progress. */
class BackupModel(
    private val api: EngineApi,
    private val store: PhoneStore,
    private val files: FilesModel,
    private val everything: BackupNow,
    /** Whether Android lets the app at the files of the phone. */
    private val filesAllowed: () -> Boolean = { true },
) {
    private val ui = MutableStateFlow(BackupUi(excluded = store.excluded, withoutPermissions = store.withoutPermissions))
    val state: StateFlow<BackupUi> = ui

    suspend fun refresh() {
        try {
            val status = api.status()
            val apps = api.apps().filterNot { it.system }.sortedBy { it.label.lowercase() }
            val runs = or(emptyList()) { api.runs() }
            val filesRunning = runs.filter { it.running && it.domain == "files" && it.kind == "backup" }.map { it.target }
            val wifi = or(ui.value.wifiSaved) { api.wifi().saved }
            val phoneRuns = or(listOfNotNull(ui.value.going, ui.value.last)) { api.phoneRuns() }
            val ended = phoneRuns.lastBackup()
            val lastEnd = maxOf(ui.value.lastEnd, runs.maxOfOrNull { it.finishedAt } ?: 0, phoneRuns.maxOfOrNull { it.finishedAt } ?: 0)
            // A plan may have run while the app was open.
            if (lastEnd > ui.value.lastEnd) loadFolders()
            val last = or(ui.value.lastBackup) { api.lastBackupAt(apps.map { it.lastBackup } + ui.value.folders.map { it.lastBackup }, ended) }
            val hero = heroOf(
                storageChosen = store.storage != null,
                // Android shows the folders of the storage without the files even to an app it keeps out.
                accessAllowed = status.root || status.shizuku || status.storageAccess && filesAllowed(),
                run = status.run,
                lastBackup = last,
                lastFailed = !status.run.running && (status.run.failures.isNotEmpty() || phoneRuns.lastBackupFailed()),
                filesRunning = filesRunning.isNotEmpty(),
            )
            ui.update {
                it.copy(
                    hero = hero, run = status.run, apps = apps, lastBackup = last, lastEnd = lastEnd, last = ended, going = phoneRuns.firstOrNull { it.kind == "backup" && it.running }, loaded = true, problem = null,
                    root = status.root, excluded = store.excluded, withoutPermissions = store.withoutPermissions, wifiSaved = wifi, filesRunning = filesRunning,
                )
            }
        } catch (e: EngineRefused) {
            ui.update { it.copy(problem = e.message, loaded = true, hero = if (store.storage == null) Hero.NoStorage else it.hero) }
        }
    }

    /** Reads the folders of the backup, with the sizes that are known. */
    suspend fun loadFolders() {
        val folders = or(ui.value.folders) { files.folders() }
        ui.update { old -> old.copy(folders = folders.map { f -> f.copy(bytes = old.folders.firstOrNull { it.path == f.path }?.bytes) }) }
    }

    /** Counts what each folder of the backup holds. */
    suspend fun measureFolders() = ui.value.folders.forEach { folder ->
        val bytes = files.size(folder)
        ui.update { old -> old.copy(folders = old.folders.map { if (it.path == folder.path) it.copy(bytes = bytes) else it }) }
    }

    suspend fun addFolder(path: List<String>): Boolean = files.add(path, store.storage?.repo ?: "").also { loadFolders() }

    suspend fun removeFolder(folder: Folder) {
        files.remove(folder)
        loadFolders()
    }

    /** Backs up every app and folder that is in the backup, and returns whether the networks that belong to it go along. */
    suspend fun backupAll(): Boolean {
        try {
            return everything.start()
        } finally {
            refresh()
        }
    }

    suspend fun backup(packages: List<String>) {
        try {
            api.backup(packages, partsWith(ui.value.root), store.storage?.repo ?: "", store.withoutPermissions, keep = store.keep)
            store.lastRun = System.currentTimeMillis() / 1000
        } finally {
            refresh()
        }
    }

    /** Stops what runs: the apps after the one they are on, and each file set at once. */
    suspend fun cancel() {
        try {
            if (ui.value.run.running) api.cancel()
            ui.value.filesRunning.forEach { api.cancelFileSet(it) }
        } finally {
            refresh()
        }
    }

    fun exclude(packages: Set<String>) {
        store.excluded = packages
        ui.update { it.copy(excluded = packages) }
    }

    /** Sets whether the permissions of [app] go into its backups. */
    fun savePermissions(app: String, on: Boolean) {
        store.withoutPermissions = if (on) store.withoutPermissions - app else store.withoutPermissions + app
        ui.update { it.copy(withoutPermissions = store.withoutPermissions) }
    }

    private suspend fun <T> or(fallback: T, ask: suspend () -> T): T = try {
        ask()
    } catch (_: EngineRefused) {
        fallback
    }

    companion object {
        /** An app's permissions belong to the app and so go along with it. */
        val ROOT_PARTS = listOf("apk", "data", "devdata", "extdata", "media", "perms")

        fun partsWith(root: Boolean) = if (root) ROOT_PARTS else listOf("apk")
    }
}
