package bombvault.halleluja.design.model

import bombvault.halleluja.design.engine.EngineApi
import bombvault.halleluja.design.engine.EngineRefused

/** Backs up everything the person chose, with or without a screen. */
class BackupNow(
    private val api: EngineApi,
    private val store: PhoneStore,
    private val device: String,
) {
    /** Whether the phone is set up to back itself up. */
    val ready: Boolean get() = store.phoneMode && store.storage != null

    /**
     * Starts one run over the apps, the networks, the records of the phone and the folders, and returns whether the networks that belong
     * to the backup go along. Throws [EngineRefused] when the engine refuses the run.
     */
    suspend fun start(): Boolean {
        val status = api.status()
        val root = status.root
        val packages = api.apps().filterNot { it.system || it.packageName in store.excluded }.map { it.packageName }
        val folders = api.fileSets().map { it.id }
        api.keepChoices(device, store.snapshot())
        val networks = if (root && store.wifi) savedNetworks() else 0
        api.backup(
            packages, BackupModel.partsWith(root), store.storage?.repo ?: "", store.withoutPermissions,
            folders, wifi = networks != null && networks > 0,
            records = store.recordsFor(status).map { it.engine }, accounts = store.accountsFor(status).map { it.engine }, keep = store.keep,
        )
        store.lastRun = System.currentTimeMillis() / 1000
        return networks != null
    }

    private suspend fun savedNetworks(): Int? = try {
        api.wifi().saved
    } catch (_: EngineRefused) {
        null
    }
}
