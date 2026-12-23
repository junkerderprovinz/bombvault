package bombvault.halleluja.design.model

import bombvault.halleluja.design.engine.AppEntry
import bombvault.halleluja.design.engine.AppVersion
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
    /** The folder below shared storage that takes the files of the apps and folders, or null for where they came from. */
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
    /** The apps with backups by package, also those that are gone from the phone. */
    val labels: Map<String, AppEntry> = emptyMap(),
    /** The version code of each app on the phone by package. */
    val installed: Map<String, Long> = emptyMap(),
    val root: Boolean = false,
    val wifi: WifiState = WifiState(0, 0),
    val sheet: Sheet? = null,
) {
    val run: BackupRun? get() = runs.getOrNull(chosen)

    fun runAt(at: Long): BackupRun? = runs.firstOrNull { it.at == at }

    /** The apps the chosen backup can install that are not on the phone. */
    val missing: List<String> get() = installers().filter { it.packageName !in installed }.map { it.packageName }

    /** The apps the chosen backup holds in a newer release than the phone has. */
    val newer: List<String> get() = installers().filter { it.versionCode > (installed[it.packageName] ?: Long.MAX_VALUE) }.map { it.packageName }

    private fun installers() = run?.versions.orEmpty().filter { it.part == Part.App.engine }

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
    private val ui = MutableStateFlow(RestoreUi(sheet = store.restoreProblem.takeIf { it.isNotEmpty() }?.let(::untold)))
    val state: StateFlow<RestoreUi> = ui

    suspend fun refresh() {
        try {
            val status = api.status()
            val apps = api.apps().associateBy { it.packageName }
            val versions = api.allVersions().filter { it.part != RestoreUi.WIFI }.groupBy { it.packageName }
            val folders = api.fileSets().flatMap { set ->
                api.snapshots(set.id).map { FolderStand(set.id, set.name, set.path.trim('/'), it.id, it.at, it.bytes) }
            }
            val noted = api.phoneRuns(EVENTS)
            val runs = backupRuns(versions, folders, noted)
            val wifi = api.wifi()
            val events = api.runs(EVENTS)
            ui.update {
                it.copy(
                    loaded = true, problem = null, runs = runs, events = events, phoneRuns = noted,
                    labels = versions.mapValues { (id, all) -> apps[id] ?: gone(id, all) }, installed = apps.mapValues { (_, a) -> a.versionCode },
                    root = status.root, wifi = wifi, chosen = it.chosen.coerceIn(0, (runs.size - 1).coerceAtLeast(0)),
                )
            }
        } catch (e: EngineRefused) {
            ui.update { it.copy(loaded = true, problem = e.message) }
        }
    }

    private fun gone(packageName: String, versions: List<AppVersion>): AppEntry {
        val last = versions.maxBy { it.at }
        return AppEntry(packageName, last.label.ifEmpty { packageName }, last.versionName, false, "", last.at, last.bytes, versions.map { it.part }.distinct())
    }

    fun choose(i: Int) = ui.update { it.copy(chosen = i) }

    /** Chooses the backup that ended [at], if it is still there. */
    fun chooseAt(at: Long) = ui.update { s -> s.runs.indexOfFirst { it.at == at }.takeIf { it >= 0 }?.let { s.copy(chosen = it) } ?: s }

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

    fun close() {
        store.restoreProblem = ""
        ui.update { it.copy(sheet = null) }
    }

    fun togglePart(part: Part) = change { it.copy(parts = if (part in it.parts) it.parts - part else it.parts + part) }

    fun toggleDeviceIds() = change { it.copy(deviceIds = !it.deviceIds) }

    fun target(path: String?) = change { it.copy(target = path) }

    /** Brings back what the window lists. One thing that fails does not keep the rest from coming back. */
    suspend fun restore() {
        val s = ui.value
        val sheet = s.sheet ?: return
        val run = s.run ?: return
        store.restoreProblem = ""
        change { it.copy(phase = Sheet.Phase.Running, percent = 0, problem = null) }
        val failed = mutableListOf<String>()
        for (folder in sheet.folders) failed += problemOf("${folder.name}: ") { restoreFolder(folder, sheet.target) }
        if (sheet.wifi) {
            failed += problemOf {
                api.restoreWifi()
                follow {}
            }
        }
        // The device IDs of the apps restart the phone, which would cut off whatever came after them.
        if (sheet.packages.isNotEmpty() && sheet.parts.isNotEmpty()) failed += problemOf { restoreApps(s, sheet, run) }
        if (failed.isEmpty()) {
            change { it.copy(phase = Sheet.Phase.Done, percent = 100) }
            return
        }
        val problem = failed.distinct().joinToString("\n")
        // That restart also takes the window away, maybe before anyone read it.
        store.restoreProblem = problem
        ui.update { it.copy(sheet = (it.sheet ?: sheet).copy(phase = Sheet.Phase.Error, problem = problem)) }
    }

    private inline fun problemOf(what: String = "", work: () -> Unit): List<String> = try {
        work()
        emptyList()
    } catch (e: EngineRefused) {
        listOf(what + e.message)
    }

    private suspend fun restoreApps(s: RestoreUi, sheet: Sheet, run: BackupRun) {
        val parts = sheet.parts.map { it.engine } + if (s.root && sheet.target == null && Part.App in sheet.parts) listOf(PERMISSIONS) else emptyList()
        val wanted = run.versions.filter { it.packageName in sheet.packages && it.part in parts }
        api.restoreVersions(wanted.map { it.id }, sheet.deviceIds && sheet.target == null, sheet.target)
        follow { percent -> change { it.copy(percent = percent) } }
    }

    private suspend fun follow(onPercent: (Int) -> Unit) {
        while (true) {
            val now = api.status().run
            onPercent(now.percent())
            if (!now.running) {
                if (now.errors.isNotEmpty()) throw EngineRefused(now.errors.joinToString("\n"))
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

    private fun untold(problem: String) = Sheet(Scope.Picked, emptyList(), emptyList(), wifi = false, held = emptySet(), phase = Sheet.Phase.Error, problem = problem)

    private inline fun change(to: (Sheet) -> Sheet) = ui.update { s -> s.sheet?.let { s.copy(sheet = to(it)) } ?: s }

    private companion object {
        const val POLL_MS = 700L
        const val EVENTS = 200
        const val PERMISSIONS = "perms"
    }
}
