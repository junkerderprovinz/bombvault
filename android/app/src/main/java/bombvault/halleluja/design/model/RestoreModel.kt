package bombvault.halleluja.design.model

import bombvault.halleluja.design.engine.AppEntry
import bombvault.halleluja.design.engine.EngineApi
import bombvault.halleluja.design.engine.EngineRefused
import kotlinx.coroutines.delay
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.update

/** The parts of an app the person can bring back, with the part the engine calls each. */
enum class Part(val engine: String) { App("apk"), Data("data"), Protected("devdata"), Shared("extdata"), Media("media") }

/** The window that asks what to bring back and then shows how it goes. */
data class Sheet(
    val phase: Phase = Phase.Choose,
    val all: Boolean = true,
    val parts: Set<Part> = emptySet(),
    val deviceIds: Boolean = false,
    val percent: Int = 0,
    val problem: String? = null,
) {
    enum class Phase { Choose, Running, Done, Error }
}

data class RestoreUi(
    val loaded: Boolean = false,
    val problem: String? = null,
    val runs: List<BackupRun> = emptyList(),
    val chosen: Int = 0,
    val labels: Map<String, AppEntry> = emptyMap(),
    val selected: Set<String> = emptySet(),
    val root: Boolean = false,
    val sheet: Sheet? = null,
) {
    val run: BackupRun? get() = runs.getOrNull(chosen)
}

/** What Wiederherstellen shows: the backups the engine holds and the way back. */
class RestoreModel(private val api: EngineApi, private val store: PhoneStore) {
    private val ui = MutableStateFlow(RestoreUi())
    val state: StateFlow<RestoreUi> = ui

    suspend fun refresh() {
        try {
            val status = api.status()
            val apps = api.apps().filter { it.lastBackup > 0 }
            val runs = backupRuns(apps.associate { it.packageName to api.versions(it.packageName) })
            ui.update { it.copy(loaded = true, problem = null, runs = runs, labels = apps.associateBy { a -> a.packageName }, root = status.root, chosen = it.chosen.coerceIn(0, (runs.size - 1).coerceAtLeast(0))) }
        } catch (e: EngineRefused) {
            ui.update { it.copy(loaded = true, problem = e.message) }
        }
    }

    fun choose(i: Int) = ui.update { it.copy(chosen = i, selected = emptySet()) }

    fun toggle(pkg: String) = ui.update { it.copy(selected = if (pkg in it.selected) it.selected - pkg else it.selected + pkg) }

    fun clearSelection() = ui.update { it.copy(selected = emptySet()) }

    fun selectAll(on: Boolean) = ui.update { it.copy(selected = if (on) it.run?.packages.orEmpty().toSet() else emptySet()) }

    fun open(all: Boolean) = ui.update {
        it.copy(sheet = Sheet(all = all, parts = setOf(Part.App, Part.Data, Part.Shared) + if (it.root) setOf(Part.Protected) else emptySet(), deviceIds = it.root))
    }

    fun close() = ui.update { it.copy(sheet = null) }

    fun togglePart(part: Part) = ui.update { s ->
        s.sheet?.let { sh -> s.copy(sheet = sh.copy(parts = if (part in sh.parts) sh.parts - part else sh.parts + part)) } ?: s
    }

    fun toggleDeviceIds() = ui.update { s -> s.sheet?.let { s.copy(sheet = it.copy(deviceIds = !it.deviceIds)) } ?: s }

    suspend fun restore() {
        val s = ui.value
        val sheet = s.sheet ?: return
        val run = s.run ?: return
        val packages = if (sheet.all) run.packages else run.packages.filter { it in s.selected }
        val parts = sheet.parts.map { it.engine }
        ui.update { it.copy(sheet = sheet.copy(phase = Sheet.Phase.Running, percent = 0, problem = null)) }
        try {
            if (s.chosen == 0) restoreLatest(packages, parts, sheet.deviceIds) else restoreRun(run, packages, parts)
            ui.update { it.copy(sheet = sheet.copy(phase = Sheet.Phase.Done, percent = 100), selected = emptySet()) }
        } catch (e: EngineRefused) {
            ui.update { it.copy(sheet = sheet.copy(phase = Sheet.Phase.Error, problem = e.message)) }
        }
    }

    private suspend fun restoreLatest(packages: List<String>, parts: List<String>, deviceIds: Boolean) {
        api.restore(packages, parts, store.storage?.repo ?: "", deviceIds)
        while (true) {
            val run = api.status().run
            ui.update { it.copy(sheet = it.sheet?.copy(percent = run.percent())) }
            if (!run.running) break
            delay(POLL_MS)
        }
    }

    private suspend fun restoreRun(run: BackupRun, packages: List<String>, parts: List<String>) {
        val versions = run.versions.filter { it.packageName in packages && it.part in parts }
        versions.forEachIndexed { i, v ->
            api.restoreVersion(v.id)
            ui.update { it.copy(sheet = it.sheet?.copy(percent = (i + 1) * 100 / versions.size)) }
        }
    }

    private companion object {
        const val POLL_MS = 700L
    }
}
