package bombvault.halleluja.design.model

import bombvault.halleluja.design.engine.EngineApi
import bombvault.halleluja.design.engine.EngineRefused
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.withContext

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
}
