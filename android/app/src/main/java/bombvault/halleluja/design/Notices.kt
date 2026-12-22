package bombvault.halleluja.design

import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.Context
import android.content.Intent
import androidx.core.app.NotificationCompat

/** The notifications about the backups that carry one button. A [tag] tells several with the same id apart. */
class Notices(private val context: Context) {
    private val manager = context.getSystemService(NotificationManager::class.java)

    init {
        manager.createNotificationChannel(
            NotificationChannel(CHANNEL, context.getString(R.string.notice_channel), NotificationManager.IMPORTANCE_DEFAULT),
        )
    }

    fun show(id: Int, title: String, text: String, button: Int, does: PendingIntent, tag: String? = null) {
        val open = PendingIntent.getActivity(context, 0, Intent(context, MainActivity::class.java), PendingIntent.FLAG_IMMUTABLE)
        manager.notify(
            tag,
            id,
            NotificationCompat.Builder(context, CHANNEL)
                .setSmallIcon(R.mipmap.ic_launcher_monochrome)
                .setContentTitle(title)
                .setContentText(text)
                .setStyle(NotificationCompat.BigTextStyle().bigText(text))
                .setContentIntent(open)
                .addAction(0, context.getString(button), does)
                .setAutoCancel(true)
                .build(),
        )
    }

    fun clear(id: Int, tag: String? = null) = manager.cancel(tag, id)

    private companion object {
        const val CHANNEL = "backups"
    }
}
