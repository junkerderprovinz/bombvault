package bombvault.halleluja.design

import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.app.Service
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.content.IntentFilter
import android.content.pm.ServiceInfo
import android.net.Uri
import android.os.Build
import android.os.Handler
import android.os.IBinder
import android.os.Looper
import android.os.PowerManager
import android.os.SystemClock
import android.util.Log
import androidx.core.app.NotificationCompat
import androidx.core.content.ContextCompat
import bombvault.halleluja.design.engine.EngineApi
import bombvault.halleluja.design.engine.EngineRefused
import bombvault.halleluja.design.engine.LoopbackTransport
import bombvault.halleluja.design.model.Comeback
import bombvault.halleluja.design.model.PhoneStore
import bombvault.halleluja.design.model.PrefsValues
import bombvault.halleluja.design.model.ScheduleModel
import bombvault.halleluja.design.model.VisitTimes
import kotlinx.coroutines.launch

/**
 * Keeps the engine alive with a notification, since Android ends a background
 * process within minutes. It holds a wake lock only while a backup is under way,
 * so an idle engine does not keep the phone awake.
 */
class EngineService : Service() {
    private val main = Handler(Looper.getMainLooper())

    @Volatile
    private var alive = false

    /** Starts that failed in a row; a person's tap on the switch clears it. */
    @Volatile
    private var failures = 0

    private var lock: PowerManager.WakeLock? = null

    private val notices by lazy { Notices(this) }
    private val notice by lazy { BackupNotice(this, notices) }
    private val comeback by lazy { ComebackNotice(this, notices) }

    private val conditions by lazy { DeviceConditions(this) }

    private val visits = VisitTimes()
    private val keeper by lazy { PlanKeeper(applicationContext, AppParts.servers ?: Servers(applicationContext)) }

    private val refresh = Runnable { Thread { Apps.publish(this) }.start() }

    private val packages = object : BroadcastReceiver() {
        override fun onReceive(context: Context, intent: Intent) {
            // An install brings several broadcasts at once, so they share one rewrite.
            main.removeCallbacks(refresh)
            main.postDelayed(refresh, PACKAGE_DELAY_MS)
            val app = intent.data?.schemeSpecificPart ?: return
            if (intent.getBooleanExtra(Intent.EXTRA_REPLACING, false)) return
            when (intent.action) {
                Intent.ACTION_PACKAGE_ADDED -> BackupTile.work.launch { comeback.installed(app) }
                Intent.ACTION_PACKAGE_REMOVED -> comeback.clear(app)
            }
        }
    }

    private val tell: () -> Unit = { main.post { refreshNotification() } }

    override fun onBind(intent: Intent?): IBinder? = null

    override fun onCreate() {
        super.onCreate()
        SmsRole.tidy(this)
        val manager = getSystemService(NotificationManager::class.java)
        manager.createNotificationChannel(
            NotificationChannel(CHANNEL, getString(R.string.engine_channel), NotificationManager.IMPORTANCE_LOW),
        )
    }

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        if (intent?.action == ACTION_STOP) {
            alive = false
            Engine.setWanted(this, false)
            show()
            Thread {
                Engine.stop()
                main.post { shutDown() }
            }.start()
            return START_NOT_STICKY
        }
        show()
        failures = 0
        if (intent?.action == ACTION_RESTART) {
            Thread { Engine.stop() }.start()
        }
        if (!alive) {
            alive = true
            Engine.listen(tell)
            conditions.start()
            ContextCompat.registerReceiver(
                this,
                packages,
                IntentFilter().apply {
                    addAction(Intent.ACTION_PACKAGE_ADDED)
                    addAction(Intent.ACTION_PACKAGE_REMOVED)
                    addAction(Intent.ACTION_PACKAGE_REPLACED)
                    addDataScheme("package")
                },
                ContextCompat.RECEIVER_NOT_EXPORTED,
            )
            Thread { keepRunning() }.apply { isDaemon = true }.start()
        }
        if (intent?.action == ACTION_BACK_UP) {
            notice.clear()
            BackupTile.work.launch { BackupTile.backup(this@EngineService).tap() }
        }
        if (intent?.action == ACTION_BRING_BACK) {
            val app = intent.data?.schemeSpecificPart
            val versions = intent.getLongArrayExtra(EXTRA_VERSIONS)
            if (app != null && versions != null) BackupTile.work.launch { comeback.bringBack(app, versions.toList()) }
        }
        // Android restarts the service without an intent after it killed the
        // app, and the engine comes back with it.
        return if (restartsOnItsOwn(Build.VERSION.SDK_INT, PhoneAccess.battery(this))) {
            START_STICKY
        } else {
            START_NOT_STICKY
        }
    }

    private fun show() {
        val notification = notification()
        if (Build.VERSION.SDK_INT >= Build.VERSION_CODES.UPSIDE_DOWN_CAKE) {
            startForeground(NOTIFICATION, notification, ServiceInfo.FOREGROUND_SERVICE_TYPE_SPECIAL_USE)
        } else {
            startForeground(NOTIFICATION, notification)
        }
    }

    private fun refreshNotification() {
        getSystemService(NotificationManager::class.java).notify(NOTIFICATION, notification())
    }

    private fun notification(): Notification {
        val open = PendingIntent.getActivity(
            this, 0, Intent(this, MainActivity::class.java), PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT,
        )
        val stop = PendingIntent.getService(
            this, 1, Intent(this, EngineService::class.java).setAction(ACTION_STOP), PendingIntent.FLAG_IMMUTABLE,
        )
        return NotificationCompat.Builder(this, CHANNEL)
            .setSmallIcon(R.mipmap.ic_launcher_monochrome)
            .setContentTitle(getString(R.string.app_name))
            .setContentText(getString(R.string.engine_running))
            .setContentIntent(open)
            .addAction(0, getString(R.string.engine_stop), stop)
            .setOngoing(true)
            .setOnlyAlertOnce(true)
            .setCategory(NotificationCompat.CATEGORY_SERVICE)
            .build()
    }

    /** Starts the engine, and starts it again when it dies on its own, a few times. */
    private fun keepRunning() {
        while (alive) {
            val state = Engine.state
            if (state == EngineState.Running) {
                failures = 0
            } else if (state != EngineState.Starting && failures < MAX_RESTARTS) {
                if (Engine.start(this)) BackupTile.work.launch { followRecords() } else failures++
            }
            holdWhileBusy()
            conditions.write()
            // Shizuku installs without a prompt, so it needs no one in front of the phone.
            ApkInstaller.installWithShizuku(this)
            SettingsCopies.of(this).runIfDue()
            if (Engine.state == EngineState.Running) {
                notice.check()
                if (visits.due(Engine.busy(), conditions.plugged, SystemClock.elapsedRealtime())) BackupTile.work.launch { keeper.visitAll() }
            }
            Thread.sleep(if (Engine.state == EngineState.Running) POLL_MS else RETRY_MS)
        }
    }

    /** The plans name the records of the phone, and what it hands out may have changed since the engine last ran. */
    private suspend fun followRecords() = try {
        val store = PhoneStore(PrefsValues(getSharedPreferences("phone", MODE_PRIVATE)))
        ScheduleModel(EngineApi(LoopbackTransport()), store).followRecords()
    } catch (e: EngineRefused) {
        Log.w(TAG, "the plans keep the records they name: ${e.message}")
    }

    private fun holdWhileBusy() {
        val busy = Engine.busy()
        val held = lock
        if (busy && held == null) {
            val acquired = getSystemService(PowerManager::class.java)
                .newWakeLock(PowerManager.PARTIAL_WAKE_LOCK, "bombvault:backup")
            acquired.acquire(WAKE_MAX_MS)
            lock = acquired
        } else if (!busy && held != null) {
            held.release()
            lock = null
        } else if (busy && held != null && !held.isHeld) {
            held.acquire(WAKE_MAX_MS)
        }
    }

    private fun shutDown() {
        alive = false
        lock?.takeIf { it.isHeld }?.release()
        lock = null
        stopForeground(STOP_FOREGROUND_REMOVE)
        stopSelf()
    }

    override fun onDestroy() {
        alive = false
        Engine.unlisten(tell)
        conditions.stop()
        main.removeCallbacks(refresh)
        try {
            unregisterReceiver(packages)
        } catch (_: IllegalArgumentException) {
            // It never registered, because the service stopped before it started.
        }
        lock?.takeIf { it.isHeld }?.release()
        Thread { Engine.stop() }.start()
        super.onDestroy()
    }

    companion object {
        private const val TAG = "BombVault"
        private const val CHANNEL = "engine"
        private const val NOTIFICATION = 7
        private const val ACTION_STOP = "bombvault.halleluja.design.STOP_ENGINE"
        private const val ACTION_RESTART = "bombvault.halleluja.design.RESTART_ENGINE"
        private const val ACTION_BACK_UP = "bombvault.halleluja.design.BACK_UP"
        private const val ACTION_BRING_BACK = "bombvault.halleluja.design.BRING_BACK"
        private const val EXTRA_VERSIONS = "versions"
        private const val PACKAGE_DELAY_MS = 3000L
        private const val POLL_MS = 15_000L
        private const val RETRY_MS = 3000L
        private const val MAX_RESTARTS = 3

        /** A backup that hangs does not keep the phone awake for longer than this. */
        private const val WAKE_MAX_MS = 6 * 60 * 60 * 1000L

        fun start(context: Context) {
            Engine.setWanted(context, true)
            try {
                ContextCompat.startForegroundService(context, Intent(context, EngineService::class.java))
            } catch (e: IllegalStateException) {
                // Android refuses a foreground start from the background, such as
                // before the person opened the app after an update.
                Log.w(TAG, "could not start the engine service: ${e.message}")
            }
        }

        /** Starts the engine over, so it reads the person's new choice such as root. */
        fun restart(context: Context) {
            ContextCompat.startForegroundService(
                context,
                Intent(context, EngineService::class.java).setAction(ACTION_RESTART),
            )
        }

        /** Backs up everything the person chose, also when the engine has to start for it. */
        fun backUpIntent(context: Context): PendingIntent = PendingIntent.getForegroundService(
            context, 2, Intent(context, EngineService::class.java).setAction(ACTION_BACK_UP), PendingIntent.FLAG_IMMUTABLE,
        )

        /** Brings the data of [app] back. The package in the data keeps the intents of two apps apart. */
        internal fun bringBackIntent(context: Context, app: Comeback): PendingIntent = PendingIntent.getForegroundService(
            context,
            3,
            Intent(ACTION_BRING_BACK, Uri.fromParts("package", app.packageName, null), context, EngineService::class.java)
                .putExtra(EXTRA_VERSIONS, app.versions.toLongArray()),
            PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT,
        )

        fun stop(context: Context) {
            context.startService(Intent(context, EngineService::class.java).setAction(ACTION_STOP))
        }
    }
}

// From Android 12 a restart in the background may not start a foreground
// service unless the app is exempt from battery optimization, and the refused
// start crashes the app. Without the exemption the engine waits for the app.
internal fun restartsOnItsOwn(sdk: Int, batteryExempt: Boolean): Boolean =
    sdk < Build.VERSION_CODES.S || batteryExempt
