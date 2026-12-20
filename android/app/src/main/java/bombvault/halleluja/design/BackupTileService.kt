package bombvault.halleluja.design

import android.app.PendingIntent
import android.app.StatusBarManager
import android.content.ComponentName
import android.content.Context
import android.content.Intent
import android.graphics.drawable.Icon
import android.os.Build
import android.os.Environment
import android.service.quicksettings.Tile
import android.service.quicksettings.TileService
import android.text.format.DateUtils
import bombvault.halleluja.design.engine.EngineApi
import bombvault.halleluja.design.engine.LoopbackTransport
import bombvault.halleluja.design.model.BackupNow
import bombvault.halleluja.design.model.FilesModel
import bombvault.halleluja.design.model.PhoneStore
import bombvault.halleluja.design.model.PrefsValues
import bombvault.halleluja.design.model.TileBackup
import bombvault.halleluja.design.model.TileFace
import bombvault.halleluja.design.model.TileModel
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.delay
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import kotlinx.coroutines.withTimeoutOrNull

/** The quick settings tile that backs up the phone without opening the app. */
class BackupTileService : TileService() {
    private val main = CoroutineScope(SupervisorJob() + Dispatchers.Main)
    private var watching: Job? = null

    override fun onTileAdded() = BackupTile.setAdded(this, true)

    override fun onTileRemoved() = BackupTile.setAdded(this, false)

    override fun onStartListening() {
        // The note that the tile was added is lost with the app data, while the tile stays.
        BackupTile.setAdded(this, true)
        watching = main.launch {
            while (isActive) {
                show(BackupTile.backup(this@BackupTileService).face())
                delay(POLL_MS)
            }
        }
    }

    override fun onStopListening() {
        watching?.cancel()
    }

    override fun onClick() {
        val backup = BackupTile.backup(this)
        if (!backup.ready) return openApp()
        BackupTile.work.launch { backup.tap() }
        show(TileFace.Running(null))
    }

    override fun onDestroy() {
        watching?.cancel()
        super.onDestroy()
    }

    private fun openApp() {
        val intent = Intent(this, MainActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.UPSIDE_DOWN_CAKE) {
            startActivityAndCollapse(PendingIntent.getActivity(this, 0, intent, PendingIntent.FLAG_IMMUTABLE))
        } else {
            @Suppress("DEPRECATION", "StartActivityAndCollapseDeprecated")
            startActivityAndCollapse(intent)
        }
    }

    private fun show(face: TileFace) {
        val tile = qsTile ?: return
        tile.state = if (face is TileFace.Running) Tile.STATE_ACTIVE else Tile.STATE_INACTIVE
        tile.subtitle = when (face) {
            TileFace.NotSetUp -> getString(R.string.tile_not_set_up)
            is TileFace.Running -> face.percent?.let { getString(R.string.tile_running, it) } ?: getString(R.string.ui_job_running)
            TileFace.JustNow -> getString(R.string.tile_just_now)
            is TileFace.Last -> DateUtils.getRelativeDateTimeString(this, face.at * 1000, DateUtils.DAY_IN_MILLIS, DateUtils.WEEK_IN_MILLIS, 0)
            TileFace.Never -> getString(R.string.tile_never)
            TileFace.Failed -> getString(R.string.ui_failed_title)
        }
        tile.updateTile()
    }

    private companion object {
        const val POLL_MS = 2000L
    }
}

object BackupTile {
    private const val PREFS = "tile"
    private const val ADDED = "added"

    /** Longer than the engine itself waits for its first answer. */
    private const val ENGINE_WAIT_MS = 100_000L

    /** Outlives the service, which Android drops when the panel closes. */
    internal val work = CoroutineScope(SupervisorJob() + Dispatchers.Default)

    private var shared: TileBackup? = null

    /** One for the whole process, so a panel opened again still shows the start it made before. */
    @Synchronized
    internal fun backup(context: Context): TileBackup = shared ?: create(context.applicationContext).also { shared = it }

    private fun create(app: Context): TileBackup {
        val api = EngineApi(LoopbackTransport())
        val store = PhoneStore(PrefsValues(app.getSharedPreferences("phone", Context.MODE_PRIVATE)))
        val files = FilesModel(api, Environment.getExternalStorageDirectory())
        return TileBackup(
            api,
            store,
            BackupNow(api, store, files, phoneName(app)),
            engineUp = { Engine.state == EngineState.Running },
            bringUp = { bringUp(app) },
        )
    }

    private suspend fun bringUp(app: Context): Boolean {
        if (Engine.state != EngineState.Running) EngineService.start(app)
        return withTimeoutOrNull(ENGINE_WAIT_MS) {
            while (Engine.state != EngineState.Running) delay(300)
        } != null
    }

    fun model(context: Context) = TileModel(
        canAsk = Build.VERSION.SDK_INT >= Build.VERSION_CODES.TIRAMISU,
        added = { context.getSharedPreferences(PREFS, Context.MODE_PRIVATE).getBoolean(ADDED, false) },
        request = { answer -> request(context, answer) },
    )

    internal fun setAdded(context: Context, on: Boolean) =
        context.getSharedPreferences(PREFS, Context.MODE_PRIVATE).edit().putBoolean(ADDED, on).apply()

    private fun request(context: Context, answer: (Boolean) -> Unit) {
        if (Build.VERSION.SDK_INT < Build.VERSION_CODES.TIRAMISU) return
        context.getSystemService(StatusBarManager::class.java).requestAddTileService(
            ComponentName(context, BackupTileService::class.java),
            context.getString(R.string.ui_backup_now),
            Icon.createWithResource(context, R.mipmap.ic_launcher_monochrome),
            context.mainExecutor,
        ) { result ->
            val there = result == StatusBarManager.TILE_ADD_REQUEST_RESULT_TILE_ADDED ||
                result == StatusBarManager.TILE_ADD_REQUEST_RESULT_TILE_ALREADY_ADDED
            if (there) setAdded(context, true)
            answer(there)
        }
    }
}
