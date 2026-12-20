package bombvault.halleluja.design.model

import bombvault.halleluja.design.engine.AppEntry
import bombvault.halleluja.design.engine.EngineApi
import bombvault.halleluja.design.engine.EngineRefused
import bombvault.halleluja.design.engine.EngineRun
import bombvault.halleluja.design.engine.PhoneRun
import bombvault.halleluja.design.engine.WifiState
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.update

/** The parts of an app the person can bring back, with the part the engine calls each. */
enum class Part(val engine: String) { App("apk"), Data("data"), Protected("devdata"), Shared("extdata"), Media("media") }

/** What a restore covers: one of the three lots, or what the person marked. */
enum class Scope { Apps, Folders, All, Picked }

/** The window that asks what to bring back and then shows how it goes. */
data class Sheet(
    val scope: Scope,
    val packages: List<String>,
    val folders: List<FolderStand>,
    val wifi: Boolean,
    /** The parts the chosen backup holds for these apps. */
    val held: Set<Part>,
    val parts: Set<Part> = emptySet(),
    val deviceIds: Boolean = false,
    /** Where the folders go below shared storage, or null for where they came from. */
    val target: String? = null,
    val phase: Phase = Phase.Choose,
    val percent: Int = 0,
    val problem: String? = null,
) {
    enum class Phase { Choose, Running, Done, Error }

    val count: Int get() = packages.size + folders.size + if (wifi) 1 else 0
    val ready: Boolean get() = packages.isNotEmpty() && parts.isNotEmpty() || folders.isNotEmpty() || wifi
}

data class RestoreUi(
    val loaded: Boolean = false,
    val problem: String? = null,
    val runs: List<BackupRun> = emptyList(),
    val events: List<EngineRun> = emptyList(),
    val phoneRuns: List<PhoneRun> = emptyList(),
    val chosen: Int = 0,
    val labels: Map<String, AppEntry> = emptyMap(),
    val root: Boolean = false,
    val wifi: WifiState = WifiState(0, 0),
    val sheet: Sheet? = null,
) {
    val run: BackupRun? get() = runs.getOrNull(chosen)

    /** The backups that hold [packageName], as places in [runs]. */
    fun backupsOf(packageName: String): List<Int> {
        val own = runs.indices.filter { packageName in runs[it].packages }
        return own.filter { i -> i == own.last() || runs[i].newestOf(packageName) != runs[i + 1].newestOf(packageName) }
    }

    private fun BackupRun.newestOf(packageName: String) = versions.filter { it.packageName == packageName }.maxOf { it.at }

    companion object {
        const val WIFI = "wifi"
    }
}

/** What Wiederherstellen shows: the backups the engine holds and the way back. */
class RestoreModel(private val api: EngineApi, private val store: PhoneStore) {
    private val ui = MutableStateFlow(RestoreUi())
    val state: StateFlow<RestoreUi> = ui

    suspend fun refresh() {
        try {
            val status = api.status()
            val apps = api.apps().filter { it.lastBackup > 0 }
            val folders = api.fileSets().flatMap { set ->
                api.snapshots(set.id).map { FolderStand(set.id, set.name, set.path.trim('/'), it.id, it.at, it.bytes) }
            }
            val noted = api.phoneRuns(EVENTS)
            val runs = backupRuns(apps.associate { it.packageName to api.versions(it.packageName) }, folders, noted)
            val wifi = api.wifi()
            val events = api.runs(EVENTS)
            ui.update {
                it.copy(
                    loaded = true, problem = null, runs = runs, events = events, phoneRuns = noted, labels = apps.associateBy { a -> a.packageName },
                    root = status.root, wifi = wifi, chosen = it.chosen.coerceIn(0, (runs.size - 1).coerceAtLeast(0)),
                )
            }
        } catch (e: EngineRefused) {
            ui.update { it.copy(loaded = true, problem = e.message) }
        }
    }

    fun choose(i: Int) = ui.update { it.copy(chosen = i) }

    /** Opens the window for a lot, or for what is [picked]: apps by package, folders by their set and the Wi-Fi networks by [RestoreUi.WIFI]. */
    fun open(scope: Scope, picked: Set<String> = emptySet()) = ui.update { s ->
        val run = s.run ?: return@update s
        val apps = scope == Scope.Apps || scope == Scope.All
        val folders = scope == Scope.Folders || scope == Scope.All
        val packages = run.packages.filter { apps || it in picked }
        val held = Part.entries.filter { p -> run.versions.any { it.packageName in packages && it.part == p.engine } }.toSet()
        val usual = if (s.root) setOf(Part.App, Part.Data, Part.Protected, Part.Shared) else setOf(Part.App)
        s.copy(
            sheet = Sheet(
                scope = scope,
                packages = packages,
                folders = run.folders.filter { folders || it.setId in picked },
                wifi = s.wifi.lastBackup > 0 && (scope == Scope.All || RestoreUi.WIFI in picked),
                held = held,
                parts = held intersect usual,
                deviceIds = s.root,
            ),
        )
    }

    fun close() = ui.update { it.copy(sheet = null) }

    fun togglePart(part: Part) = change { it.copy(parts = if (part in it.parts) it.parts - part else it.parts + part) }

    fun toggleDeviceIds() = change { it.copy(deviceIds = !it.deviceIds) }

    fun target(path: String?) = change { it.copy(target = path) }

    suspend fun restore() {
        val s = ui.value
        val sheet = s.sheet ?: return
        val run = s.run ?: return
        change { it.copy(phase = Sheet.Phase.Running, percent = 0, problem = null) }
        try {
            if (sheet.packages.isNotEmpty() && sheet.parts.isNotEmpty()) restoreApps(s, sheet, run)
            for (folder in sheet.folders) restoreFolder(folder, sheet.target)
            if (sheet.wifi) api.restoreWifi()
            change { it.copy(phase = Sheet.Phase.Done, percent = 100) }
        } catch (e: EngineRefused) {
            change { it.copy(phase = Sheet.Phase.Error, problem = e.message) }
        }
    }

    private suspend fun restoreApps(s: RestoreUi, sheet: Sheet, run: BackupRun) {
        val parts = sheet.parts.map { it.engine } + if (s.root && Part.App in sheet.parts) listOf(PERMISSIONS) else emptyList()
        val wanted = run.versions.filter { it.packageName in sheet.packages && it.part in parts }
        if (s.chosen > 0) {
            wanted.forEachIndexed { i, v ->
                api.restoreVersion(v.id)
                change { it.copy(percent = (i + 1) * 100 / wanted.size) }
            }
            return
        }
        api.restore(sheet.packages, parts.filter { p -> wanted.any { it.part == p } }, store.storage?.repo ?: "", sheet.deviceIds)
        while (true) {
            val now = api.status().run
            change { it.copy(percent = now.percent()) }
            if (!now.running) {
                now.errors.firstOrNull()?.let { throw EngineRefused(it) }
                return
            }
            delay(POLL_MS)
        }
    }

    /** The engine restores one folder at a time and answers before it is done, so each waits for the end of the one before. */
    private suspend fun restoreFolder(folder: FolderStand, target: String?) {
        val before = api.runs().map { it.id }.toSet()
        api.restoreFileSet(folder.setId, folder.snapshotId, target)
        while (true) {
            val own = api.runs().firstOrNull { it.id !in before && it.kind == "restore" && it.target == folder.set }
            if (own != null && !own.running) {
                if (!own.ok) throw EngineRefused(own.error)
                return
            }
            delay(POLL_MS)
        }
    }

    private inline fun change(to: (Sheet) -> Sheet) = ui.update { s -> s.sheet?.let { s.copy(sheet = to(it)) } ?: s }

    private companion object {
        const val POLL_MS = 700L
        const val EVENTS = 200
        const val PERMISSIONS = "perms"
    }
}
