package bombvault.halleluja.design.model

import bombvault.halleluja.design.engine.EngineApi
import bombvault.halleluja.design.engine.EngineRefused
import bombvault.halleluja.design.engine.Run
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.withContext

/** What the quick settings tile shows under its name. */
sealed interface TileFace {
    data object NotSetUp : TileFace

    /** [percent] is null while nothing can be counted, as with folders. */
    data class Running(val percent: Int?) : TileFace
    data object JustNow : TileFace
    data class Last(val at: Long) : TileFace
    data object Never : TileFace
    data object Failed : TileFace
}

private const val JUST_NOW_S = 120L

fun tileFace(ready: Boolean, starting: Boolean, failed: Boolean, run: Run, filesRunning: Boolean, lastRun: Long, now: Long): TileFace = when {
    !ready -> TileFace.NotSetUp
    run.running && run.kind == "backup" -> TileFace.Running(run.percent())
    starting || filesRunning -> TileFace.Running(null)
    failed || (run.kind == "backup" && run.errors.isNotEmpty()) -> TileFace.Failed
    lastRun == 0L -> TileFace.Never
    now - lastRun < JUST_NOW_S -> TileFace.JustNow
    else -> TileFace.Last(lastRun)
}

/** Backs up everything the person chose, without a screen. */
class BackupNow(
    private val api: EngineApi,
    private val store: PhoneStore,
    private val files: FilesModel,
    private val device: String,
    private val pollMs: Long = 1000,
) {
    /** Whether the phone is set up to back itself up. */
    val ready: Boolean get() = store.phoneMode && store.storage != null

    /** Starts every part that is switched on. Throws [EngineRefused] when the engine refuses one of them. */
    suspend fun start() {
        val repo = store.storage?.repo ?: return
        val root = api.status().root
        api.keepChoices(device, store.snapshot())
        // Without root the engine refuses a whole run that asks for permissions.
        val handy = root && store.group("handy")
        if (handy && api.wifi().saved > 0) {
            api.backupWifi()
            // The engine takes one app run at a time, and the networks are one.
            while (api.status().run.running) delay(pollMs)
        }
        val parts = buildList {
            if (store.group("apps")) addAll(if (root) BackupModel.ROOT_PARTS else listOf("apk"))
            if (handy) add("perms")
        }
        val packages = api.apps().filterNot { it.system || it.packageName in store.excluded }.map { it.packageName }
        if (parts.isNotEmpty() && packages.isNotEmpty()) api.backup(packages, parts, repo)
        val folders = wantedFolders()
        if (folders.isNotEmpty()) api.backupFileSets(files.ensure(folders, repo).map { it.id })
        store.lastRun = System.currentTimeMillis() / 1000
    }

    private suspend fun wantedFolders(): List<FilesModel.Wanted> = buildList {
        if (store.group("media")) {
            add(files.photoSet())
            add(files.videoSet())
        }
        if (store.group("files")) withContext(Dispatchers.IO) { files.folders() }.forEach { add(files.folderSet(it)) }
    }

    /** What the tile shows, from the engine or from the phone alone while [engineUp] is false. */
    suspend fun face(engineUp: Boolean, starting: Boolean, failed: Boolean, now: Long): TileFace {
        val (run, files) = try {
            if (engineUp) api.status().run to api.filesRunning() else Run() to emptyList()
        } catch (_: EngineRefused) {
            Run() to emptyList()
        }
        return tileFace(ready, starting, failed, run, files.isNotEmpty(), store.lastRun, now)
    }
}
