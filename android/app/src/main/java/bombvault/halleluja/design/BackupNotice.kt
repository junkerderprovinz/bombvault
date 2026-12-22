package bombvault.halleluja.design

import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.Context
import android.content.Intent
import android.text.format.DateUtils
import androidx.core.app.NotificationCompat
import bombvault.halleluja.design.engine.EngineApi
import bombvault.halleluja.design.engine.EngineRefused
import bombvault.halleluja.design.engine.LoopbackTransport
import bombvault.halleluja.design.model.BackupAlarm
import bombvault.halleluja.design.model.BackupWatch
import bombvault.halleluja.design.model.PhoneStore
import bombvault.halleluja.design.model.PrefsValues
import kotlinx.coroutines.runBlocking

/** The notification that says a backup failed or stays away, with a button that starts one. */
class BackupNotice(private val context: Context) {
    private val manager = context.getSystemService(NotificationManager::class.java)
    private val watch = BackupWatch(
        EngineApi(LoopbackTransport()),
        PhoneStore(PrefsValues(context.getSharedPreferences("phone", Context.MODE_PRIVATE))),
        ::say,
    )

    init {
        manager.createNotificationChannel(
            NotificationChannel(CHANNEL, context.getString(R.string.notice_channel), NotificationManager.IMPORTANCE_DEFAULT),
        )
    }

    fun check() = try {
        runBlocking { watch.check() }
    } catch (_: EngineRefused) {
        // The next beat of the service asks again.
    }

    fun clear() = manager.cancel(NOTIFICATION)

    private fun say(alarm: BackupAlarm?) = when (alarm) {
        null -> clear()
        is BackupAlarm.Failed -> show(R.string.notice_failed, alarm.reason.ifEmpty { context.getString(R.string.ui_hero_failed_sub) })
        is BackupAlarm.Overdue -> show(
            R.string.notice_overdue,
            if (alarm.last == 0L) {
                context.getString(R.string.notice_never)
            } else {
                context.getString(R.string.notice_last, DateUtils.formatDateTime(context, alarm.last * 1000, DateUtils.FORMAT_SHOW_DATE))
            },
        )
    }

    private fun show(title: Int, text: String) {
        val open = PendingIntent.getActivity(context, 0, Intent(context, MainActivity::class.java), PendingIntent.FLAG_IMMUTABLE)
        manager.notify(
            NOTIFICATION,
            NotificationCompat.Builder(context, CHANNEL)
                .setSmallIcon(R.mipmap.ic_launcher_monochrome)
                .setContentTitle(context.getString(title))
                .setContentText(text)
                .setStyle(NotificationCompat.BigTextStyle().bigText(text))
                .setContentIntent(open)
                .addAction(0, context.getString(R.string.ui_try_again), EngineService.backUpIntent(context))
                .setAutoCancel(true)
                .build(),
        )
    }

    private companion object {
        const val CHANNEL = "backups"
        const val NOTIFICATION = 8
    }
}
