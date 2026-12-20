package bombvault.halleluja.design.model

import bombvault.halleluja.design.engine.EngineApi
import bombvault.halleluja.design.engine.EngineRefused
import kotlinx.coroutines.delay

/** Backs up everything the person chose, with or without a screen. */
class BackupNow(
    private val api: EngineApi,
    private val store: PhoneStore,
    private val device: String,
    private val pollMs: Long = 500,
) {
    /** Whether the phone is set up to back itself up. */
    val ready: Boolean get() = store.phoneMode && store.storage != null

    /**
     * Starts the networks, the apps and the folders, and returns whether the networks that belong to the
     * backup are safe too. Throws [EngineRefused] when the engine refuses the apps or the folders.
     */
    suspend fun start(): Boolean {
        val repo = store.storage?.repo ?: ""
        val root = api.status().root
        val packages = api.apps().filterNot { it.system || it.packageName in store.excluded }.map { it.packageName }
        val folders = api.fileSets().map { it.id }
        api.keepChoices(device, store.snapshot())
        val networks = !root || !store.wifi || backupNetworks(repo)
        if (packages.isNotEmpty()) api.backup(packages, BackupModel.partsWith(root), repo)
        if (folders.isNotEmpty()) api.backupFileSets(folders)
        store.lastRun = System.currentTimeMillis() / 1000
        return networks
    }

    // The engine does one run at a time, and this one is over in a moment.
    private suspend fun backupNetworks(repo: String): Boolean {
        try {
            if (api.wifi().saved == 0) return true
            api.backupWifi(repo)
        } catch (_: EngineRefused) {
            return false
        }
        while (true) {
            val run = api.status().run
            if (!run.running) return run.errors.isEmpty()
            delay(pollMs)
        }
    }
}
