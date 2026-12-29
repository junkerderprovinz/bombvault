package bombvault.halleluja.design.model

import bombvault.halleluja.design.engine.EngineApi
import bombvault.halleluja.design.engine.Failure

/** What is wrong with the backups of this phone while nobody looks at the app. */
sealed interface BackupAlarm {
    /** The last backup came to nothing, or left something out. */
    data class Failed(val run: String, val reason: Failure?) : BackupAlarm

    /** The plan has not brought a backup for days. [last] is when one worked last, or 0 when none ever did. */
    data class Overdue(val last: Long) : BackupAlarm
}

/** Watches the backups from the background and says once when one failed or stays away. */
class BackupWatch(
    private val api: EngineApi,
    private val store: PhoneStore,
    /** Shows a warning, or takes it back with null once a backup worked. */
    private val say: (BackupAlarm?) -> Unit,
    private val clock: () -> Long = { System.currentTimeMillis() / 1000 },
) {
    suspend fun check() {
        if (!store.phoneMode || store.storage == null) return
        val runs = api.phoneRuns().filter { it.kind == "backup" }
        if (runs.any { it.running }) return
        val last = runs.filter { it.status != "cancelled" }.maxByOrNull { it.startedAt }
        val alarm = if (last != null && !last.ok) BackupAlarm.Failed(last.id, last.failure) else overdue(last?.finishedAt ?: 0)
        val key = alarm?.key.orEmpty()
        if (key == store.warned) return
        say(alarm)
        store.warned = key
    }

    private fun overdue(last: Long): BackupAlarm? {
        if (!store.scheduleOn) return null
        val now = clock()
        if (last == 0L && store.waitingSince == 0L) store.waitingSince = now
        val waits = now - if (last > 0) last else store.waitingSince
        return if (waits > (store.timing.restDays + GRACE_DAYS) * DAY_S) BackupAlarm.Overdue(last) else null
    }

    private val BackupAlarm.key: String get() = when (this) {
        is BackupAlarm.Failed -> "failed $run"
        is BackupAlarm.Overdue -> "overdue $last"
    }

    private companion object {
        const val DAY_S = 24 * 3600L

        /** A plan that waits for Wi-Fi or the charger may be this late before anyone is told. */
        const val GRACE_DAYS = 2
    }
}
