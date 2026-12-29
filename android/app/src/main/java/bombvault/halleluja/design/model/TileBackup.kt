package bombvault.halleluja.design.model

import bombvault.halleluja.design.engine.EngineApi
import bombvault.halleluja.design.engine.EngineRefused
import bombvault.halleluja.design.engine.Run
import java.util.concurrent.atomic.AtomicBoolean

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

fun tileFace(ready: Boolean, starting: Boolean, failed: Boolean, run: Run, filesRunning: Boolean, last: Long, now: Long): TileFace = when {
    !ready -> TileFace.NotSetUp
    run.running && run.kind == "backup" -> TileFace.Running(run.percent())
    starting || filesRunning -> TileFace.Running(null)
    failed || (run.kind == "backup" && run.failures.isNotEmpty()) -> TileFace.Failed
    last == 0L -> TileFace.Never
    now - last < JUST_NOW_S -> TileFace.JustNow
    else -> TileFace.Last(last)
}

/** The backup behind the quick settings tile. */
class TileBackup(
    private val api: EngineApi,
    private val store: PhoneStore,
    private val backup: BackupNow,
    private val engineUp: () -> Boolean,
    /** Starts the engine when it is off and returns whether it answers. */
    private val bringUp: suspend () -> Boolean,
    private val clock: () -> Long = { System.currentTimeMillis() / 1000 },
) {
    private val starting = AtomicBoolean()

    /** When the last tap came to nothing, which a later backup makes up for. */
    @Volatile
    private var failedAt = 0L

    val ready: Boolean get() = backup.ready

    /** Starts a backup unless one is on its way. */
    suspend fun tap() {
        if (!starting.compareAndSet(false, true)) return
        try {
            failedAt = 0
            if (!bringUp()) {
                failedAt = clock()
            } else if (!api.status().run.running && api.filesRunning().isEmpty()) {
                backup.start()
            }
        } catch (_: EngineRefused) {
            failedAt = clock()
        } finally {
            starting.set(false)
        }
    }

    suspend fun face(): TileFace {
        var run = Run()
        var filesRunning = false
        var last = store.lastRun
        if (engineUp()) {
            try {
                run = api.status().run
                filesRunning = api.filesRunning().isNotEmpty()
                // Planned backups start in the engine, so only it knows the last one.
                last = api.lastBackupAt(api.apps().map { it.lastBackup } + api.fileSets().map { it.lastBackup }, api.phoneRuns().lastBackup())
            } catch (_: EngineRefused) {
                // The tile shows what the phone knows by itself.
            }
        }
        return tileFace(ready, starting.get(), failedAt > last, run, filesRunning, last, clock())
    }
}
