package bombvault.halleluja.design.model

import bombvault.halleluja.design.engine.EngineApi

/** An app someone installed again while its data lies in a backup from [at]. */
data class Comeback(val packageName: String, val label: String, val at: Long, val versions: List<Long>)

/** Looks for the data of freshly installed apps, which only comes back with root. */
class Comebacks(private val api: EngineApi, private val clock: () -> Long = { System.currentTimeMillis() / 1000 }) {
    suspend fun of(packageName: String): Comeback? {
        if (!api.status().root || restoring()) return null
        val newest = api.versions(packageName).filter { it.part != Part.App.engine }.sortedByDescending { it.at }.distinctBy { it.part }
        val data = newest.firstOrNull { it.part != PERMISSIONS } ?: return null
        return Comeback(packageName, data.label, data.at, newest.map { it.id })
    }

    /** A restore installs apps itself, and Android tells of the last one a moment after it is done. */
    private suspend fun restoring(): Boolean =
        api.phoneRuns().any { it.kind == "restore" && (it.running || clock() - it.finishedAt < SETTLE_S) }

    private companion object {
        const val SETTLE_S = 60
    }
}
