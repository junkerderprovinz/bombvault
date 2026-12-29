package bombvault.halleluja.design.model

import bombvault.halleluja.design.engine.AppEntry
import bombvault.halleluja.design.engine.AppVersion
import bombvault.halleluja.design.engine.EngineApi
import bombvault.halleluja.design.engine.EngineRefused
import bombvault.halleluja.design.engine.EngineRun
import bombvault.halleluja.design.engine.Failure
import bombvault.halleluja.design.engine.PhoneRun
import bombvault.halleluja.design.engine.WifiState
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.update

/** The parts of an app the person can bring back, with the part the engine calls each. */
enum class Part(val engine: String) { App("apk"), Data("data"), Protected("devdata"), Shared("extdata"), Media("media") }

/** The part with the permissions, which the person never picks on its own. */
internal const val PERMISSIONS = "perms"

/** What a restore covers: one of the three lots, or what the person marked. */
enum class Scope { Apps, Folders, All, Picked }

/** The window that asks what to bring back and then shows how it goes. */
data class Sheet(
    val scope: Scope,
    val packages: List<String>,
    val folders: List<FolderStand>,
    val wifi: Boolean,
    /** The newest backup of each record of the phone that comes back. */
    val records: List<AppVersion>,
    /** The parts the chosen backup holds for these apps. */
    val held: Set<Part>,
    val parts: Set<Part> = emptySet(),
    val deviceIds: Boolean = false,
    /** The apps whose installer in the backup does not run on this phone. */
    val unfit: Set<String> = emptySet(),
    /** Those of [unfit] the phone does not have, so their data has no app to go into. */
    val homeless: Set<String> = emptySet(),
    /** The folder below shared storage that takes the files of the apps and folders, or null for where they came from. */
    val target: String? = null,
    val phase: Phase = Phase.Choose,
    val percent: Int = 0,
    val problem: String? = null,
    /** Whether the app stood in for the SMS app, which has its place again. */
    val smsBack: Boolean = false,
) {
    /** [Partly] is the end of a restore that only the messages are missing from. */
    enum class Phase { Choose, Running, Done, Partly, Error }

    val count: Int get() = packages.size + folders.size + records.size + if (wifi) 1 else 0
    val ready: Boolean get() = packages.any { p -> parts.any { brings(p, it) } } || folders.isNotEmpty() || wifi || records.isNotEmpty()

    /** Whether [part] of [packageName] comes back. A folder takes everything, the phone only what it can run. */
    fun brings(packageName: String, part: Part): Boolean =
        part in parts && (target != null || packageName !in unfit || part != Part.App && packageName !in homeless)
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
    /** The newest backup of each record of the phone, empty while the engine cannot reach them. */
    val records: Map<PhoneRecord, AppVersion> = emptyMap(),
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

/** The installs a restore without root leaves to Android, which asks the person about each. */
interface AppInstalls {
    /** Whether one of [packages] still has to be installed. */
    suspend fun waiting(packages: Set<String>): Boolean

    /** Those of [packages] whose install was cancelled or did not work. */
    fun failed(packages: Set<String>): Set<String>

    object None : AppInstalls {
        override suspend fun waiting(packages: Set<String>) = false

        override fun failed(packages: Set<String>) = emptySet<String>()
    }
}

/** What Wiederherstellen shows: the backups the engine holds and the way back. */
class RestoreModel(
    private val api: EngineApi,
    private val store: PhoneStore,
    private val phone: ThisPhone,
    private val installs: AppInstalls = AppInstalls.None,
    /** Says why something failed to the person. */
    private val words: (Failure) -> String = { it.sentence },
) {
    private val ui = MutableStateFlow(RestoreUi(sheet = untold()))
    val state: StateFlow<RestoreUi> = ui

    suspend fun refresh() {
        try {
            val status = api.status()
            val apps = api.apps().associateBy { it.packageName }
            val all = api.allVersions()
            val records = PhoneRecord.entries.mapNotNull { r -> all.filter { it.part == r.engine }.maxByOrNull { it.at }?.let { r to it } }.toMap()
            val (ofPhone, ofApps) = all.partition { it.part == RestoreUi.WIFI || PhoneRecord.of(listOf(it.part)).isNotEmpty() }
            val versions = ofApps.groupBy { it.packageName }
            val folders = api.fileSets().flatMap { set ->
                api.snapshots(set.id).map { FolderStand(set.id, set.name, set.path.trim('/'), it.id, it.at, it.bytes, it.protected) }
            }
            val noted = api.phoneRuns(EVENTS)
            val runs = backupRuns(versions, folders, noted, ofPhone)
            val wifi = api.wifi()
            val events = api.runs(EVENTS)
            ui.update {
                it.copy(
                    loaded = true, problem = null, runs = runs, events = events, phoneRuns = noted,
                    labels = versions.mapValues { (id, all) -> apps[id] ?: gone(id, all) }, installed = apps.mapValues { (_, a) -> a.versionCode },
                    root = status.root, wifi = wifi, records = if (status.records) records else emptyMap(),
                    chosen = it.chosen.coerceIn(0, (runs.size - 1).coerceAtLeast(0)),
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

    /** Writes [note] on the chosen backup and protects what it wrote, or gives that free again. */
    suspend fun change(note: String, protected: Boolean) {
        val run = ui.value.run ?: return
        api.changeBackup(
            run.by?.id.orEmpty(), run.ownVersions.map { it.id }, run.ownFolders.associate { it.setId to it.snapshotId },
            note.takeIf { run.by != null }, protected.takeIf { it != run.protected },
        )
        refresh()
    }

    /** Chooses the backup that ended [at], if it is still there. */
    fun chooseAt(at: Long) = ui.update { s -> s.runs.indexOfFirst { it.at == at }.takeIf { it >= 0 }?.let { s.copy(chosen = it) } ?: s }

    /** Opens the window for a lot, or for what is [picked]: apps by package, folders by their set, the Wi-Fi networks by [RestoreUi.WIFI] and records by their part. */
    fun open(scope: Scope, picked: Set<String> = emptySet()) = ui.update { s ->
        val run = s.run ?: return@update s
        val apps = scope == Scope.Apps || scope == Scope.All
        val folders = scope == Scope.Folders || scope == Scope.All
        val packages = run.packages.filter { apps || it in picked }
        val unfit = run.versions.filter { it.part == Part.App.engine && it.packageName in packages && !phone.runs(it.minSdk, it.abis) }.map { it.packageName }.toSet()
        val held = Part.entries.filter { p -> run.versions.any { it.packageName in packages && it.part == p.engine } }.toSet()
        val usual = if (s.root) setOf(Part.App, Part.Data, Part.Protected, Part.Shared) else setOf(Part.App)
        s.copy(
            sheet = Sheet(
                scope = scope,
                packages = packages,
                folders = run.folders.filter { folders || it.setId in picked },
                wifi = s.wifi.lastBackup > 0 && (scope == Scope.All || RestoreUi.WIFI in picked),
                records = s.records.filter { (r, _) -> scope == Scope.All || r.engine in picked }.values.toList(),
                held = held,
                parts = held intersect usual,
                deviceIds = s.root,
                unfit = unfit,
                homeless = unfit - s.installed.keys,
            ),
        )
    }

    fun close() {
        store.restoreProblem = ""
        store.smsBack = false
        ui.update { it.copy(sheet = null) }
    }

    fun togglePart(part: Part) = sheet { it.copy(parts = if (part in it.parts) it.parts - part else it.parts + part) }

    fun toggleDeviceIds() = sheet { it.copy(deviceIds = !it.deviceIds) }

    fun target(path: String?) = sheet { it.copy(target = path) }

    /**
     * Brings back what the window lists. One thing that fails does not keep the rest from coming back, and neither do the records Android
     * [refused], each with the line that says so. [notInstalled] says it of an app whose install was cancelled or failed. [giveBack] ends
     * the time as the SMS app, which can end the process too.
     */
    suspend fun restore(refused: Map<PhoneRecord, String> = emptyMap(), notInstalled: String = "", giveBack: (suspend () -> Unit)? = null) {
        val s = ui.value
        val sheet = s.sheet ?: return
        val run = s.run ?: return
        store.restoreProblem = ""
        sheet { it.copy(phase = Sheet.Phase.Running, percent = 0, problem = null) }
        val (left, records) = sheet.records.partition { v -> v.part in refused.keys.map { it.engine } }
        val onlyMessages = refused.keys == setOf(PhoneRecord.Messages)
        val failed = if (onlyMessages) mutableListOf() else refused.values.toMutableList()
        for (folder in sheet.folders) failed += problemOf("${folder.name}: ") { restoreFolder(folder, sheet.target) }
        if (sheet.wifi) {
            failed += problemOf {
                api.restoreWifi()
                follow {}
            }
        }
        if (records.isNotEmpty()) {
            failed += problemOf {
                api.restoreVersions(records.map { it.id })
                follow {}
            }
        }
        // The device IDs of the apps restart the phone, which would cut off whatever came after them.
        if (sheet.packages.isNotEmpty() && sheet.parts.isNotEmpty()) failed += problemOf { restoreApps(s, sheet, run, notInstalled) }
        if (failed.isEmpty()) {
            store.smsBack = giveBack != null
            giveBack?.invoke()
            sheet {
                when {
                    it.phase != Sheet.Phase.Running -> it
                    onlyMessages -> it.onlyRecords(left)
                    else -> it.copy(phase = Sheet.Phase.Done, percent = 100, smsBack = giveBack != null)
                }
            }
            return
        }
        if (onlyMessages) failed += refused.values
        val problem = failed.distinct().joinToString("\n")
        // That restart also takes the window away, maybe before anyone read it.
        store.restoreProblem = problem
        giveBack?.invoke()
        ui.update { it.copy(sheet = (it.sheet ?: sheet).copy(phase = Sheet.Phase.Error, problem = problem)) }
    }

    private inline fun problemOf(what: String = "", work: () -> Unit): List<String> = try {
        work()
        emptyList()
    } catch (e: EngineRefused) {
        listOf(what + words(Failure(e.message.orEmpty(), e.code)))
    }

    private suspend fun restoreApps(s: RestoreUi, sheet: Sheet, run: BackupRun, notInstalled: String) {
        val wanted = run.versions.filter { v ->
            val part = Part.entries.firstOrNull { it.engine == v.part }
            val permissions = v.part == PERMISSIONS && s.root && sheet.target == null
            v.packageName in sheet.packages && if (permissions) sheet.brings(v.packageName, Part.App) else part != null && sheet.brings(v.packageName, part)
        }
        if (wanted.isEmpty()) return
        api.restoreVersions(wanted.map { it.id }, sheet.deviceIds && sheet.target == null, sheet.target)
        follow { percent -> sheet { it.copy(percent = percent) } }
        if (s.root || sheet.target != null) return
        val failed = failedInstalls(wanted.filter { it.part == Part.App.engine }.map { it.packageName }.toSet())
        if (failed.isNotEmpty()) throw EngineRefused(failed.joinToString("\n") { "${s.labels[it]?.label ?: it}: $notInstalled" })
    }

    /** Waits until Android has an answer for each of [packages], or until the window is closed. */
    private suspend fun failedInstalls(packages: Set<String>): Set<String> {
        while (installs.waiting(packages)) {
            delay(POLL_MS)
            if (ui.value.sheet?.phase != Sheet.Phase.Running) return emptySet()
        }
        return installs.failed(packages)
    }

    private suspend fun follow(onPercent: (Int) -> Unit) {
        while (true) {
            val now = api.status().run
            onPercent(now.percent())
            if (!now.running) {
                if (now.failures.isNotEmpty()) throw EngineRefused(now.failures.joinToString("\n", transform = words))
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
                if (!own.ok) throw EngineRefused(own.failure?.let(words).orEmpty())
                return
            }
            delay(POLL_MS)
        }
    }

    /** How the last restore ended, when the app went away before the person closed its window. */
    private fun untold(): Sheet? {
        val none = Sheet(Scope.Picked, emptyList(), emptyList(), wifi = false, records = emptyList(), held = emptySet())
        val problem = store.restoreProblem
        return when {
            problem.isNotEmpty() -> none.copy(phase = Sheet.Phase.Error, problem = problem)
            store.smsBack -> none.copy(phase = Sheet.Phase.Done, smsBack = true)
            else -> null
        }
    }

    /** What is left to try again once everything but [records] is back. */
    private fun Sheet.onlyRecords(records: List<AppVersion>) =
        copy(scope = Scope.Picked, packages = emptyList(), folders = emptyList(), wifi = false, records = records, phase = Sheet.Phase.Partly)

    private inline fun sheet(to: (Sheet) -> Sheet) = ui.update { s -> s.sheet?.let { s.copy(sheet = to(it)) } ?: s }

    private companion object {
        const val POLL_MS = 700L
        const val EVENTS = 200
    }
}
