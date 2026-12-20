package bombvault.halleluja.design.model

import bombvault.halleluja.design.engine.AppEntry
import bombvault.halleluja.design.engine.EngineApi
import bombvault.halleluja.design.engine.EngineRefused
import bombvault.halleluja.design.engine.Run
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.withContext

data class BackupUi(
    val hero: Hero = Hero.NoStorage,
    val run: Run = Run(),
    val apps: List<AppEntry> = emptyList(),
    val excluded: Set<String> = emptySet(),
    val lastBackup: Long = 0,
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

    /** The apps that changed since their last backup. */
    val updated: List<AppEntry> get() = picked.filter { it.lastBackup in 1..<it.updatedAt }
}

/** What Sichern shows: the apps, the folders and the run in progress. */
class BackupModel(private val api: EngineApi, private val store: PhoneStore, private val files: FilesModel) {
    private val ui = MutableStateFlow(BackupUi(excluded = store.excluded))
    val state: StateFlow<BackupUi> = ui

    suspend fun refresh() {
        try {
            val status = api.status()
            val apps = api.apps().filterNot { it.system }.sortedBy { it.label.lowercase() }
            val last = maxOf(apps.maxOfOrNull { it.lastBackup } ?: 0, ui.value.folders.maxOfOrNull { it.lastBackup } ?: 0)
            val filesRunning = or(emptyList()) { api.runs().filter { it.running && it.domain == "files" && it.kind == "backup" }.map { it.target } }
            val wifi = or(ui.value.wifiSaved) { api.wifi().saved }
            val hero = heroOf(
                storageChosen = store.storage != null,
                accessAllowed = status.root || status.shizuku || status.storageAccess,
                run = status.run,
                lastBackup = last,
                lastFailed = !status.run.running && status.run.errors.isNotEmpty(),
                filesRunning = filesRunning.isNotEmpty(),
            )
            ui.update {
                it.copy(
                    hero = hero, run = status.run, apps = apps, lastBackup = last, loaded = true, problem = null,
                    root = status.root, excluded = store.excluded, wifiSaved = wifi, filesRunning = filesRunning,
                )
            }
        } catch (e: EngineRefused) {
            ui.update { it.copy(problem = e.message, loaded = true, hero = if (store.storage == null) Hero.NoStorage else it.hero) }
        }
    }

    /** Reads the folders of the backup with their sizes. */
    suspend fun loadFolders() {
        val folders = or(ui.value.folders) { withContext(Dispatchers.IO) { files.folders() } }
        ui.update { it.copy(folders = folders) }
    }

    suspend fun addFolder(path: List<String>): Boolean = files.add(path, store.storage?.repo ?: "").also { loadFolders() }

    suspend fun removeFolder(folder: Folder) {
        files.remove(folder)
        loadFolders()
    }

    /** Backs up every app and folder that is in the backup, and returns whether the networks that belong to it are safe too. */
    suspend fun backupAll(): Boolean {
        val apps = ui.value.picked.map { it.packageName }
        val folders = ui.value.folders.map { it.id }
        var networks = true
        start {
            if (ui.value.root && store.wifi) networks = or(false) { backupNetworks() }
            if (apps.isNotEmpty()) api.backup(apps, parts(), store.storage?.repo ?: "")
            if (folders.isNotEmpty()) api.backupFileSets(folders)
        }
        return networks
    }

    // The engine does one run at a time, and this one is over in a moment.
    private suspend fun backupNetworks(): Boolean {
        api.backupWifi(store.storage?.repo ?: "")
        while (true) {
            val run = api.status().run
            if (!run.running) return run.errors.isEmpty()
            delay(POLL_MS)
        }
    }

    suspend fun backup(packages: List<String>) {
        start { api.backup(packages, parts(), store.storage?.repo ?: "") }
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

    private fun parts() = if (ui.value.root) ROOT_PARTS else listOf("apk")

    private suspend fun start(send: suspend () -> Unit) {
        try {
            send()
            store.lastRun = System.currentTimeMillis() / 1000
        } finally {
            refresh()
        }
    }

    private suspend fun <T> or(fallback: T, ask: suspend () -> T): T = try {
        ask()
    } catch (_: EngineRefused) {
        fallback
    }

    companion object {
        /** An app's permissions belong to the app and so go along with it. */
        val ROOT_PARTS = listOf("apk", "data", "devdata", "perms")
        private const val POLL_MS = 500L
    }
}
