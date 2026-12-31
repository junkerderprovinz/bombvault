package bombvault.halleluja.design

import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.content.Context
import android.content.Intent
import androidx.annotation.StringRes
import androidx.core.app.NotificationCompat
import bombvault.halleluja.design.model.NoticeChannels
import bombvault.halleluja.design.model.NoticeKind
import bombvault.halleluja.design.model.NoticeSwitches
import bombvault.halleluja.design.model.PhoneStore
import bombvault.halleluja.design.model.PrefsValues

/** What the app and Android's settings both call a kind of notice. */
@get:StringRes
val NoticeKind.title: Int
    get() = when (this) {
        NoticeKind.Failed -> R.string.notice_kind_failed
        NoticeKind.Overdue -> R.string.notice_kind_overdue
        NoticeKind.Damaged -> R.string.notice_kind_damaged
        NoticeKind.Comeback -> R.string.notice_kind_comeback
        NoticeKind.Changed -> R.string.notice_kind_changed
    }

/** The notifications about the backups, most of them with a button. A [tag] tells several with the same id apart. */
class Notices(private val context: Context) {
    private val manager = context.getSystemService(NotificationManager::class.java)

    private val channels = object : NoticeChannels {
        override val allowed get() = manager.areNotificationsEnabled()
        override fun importance(channel: String) = manager.getNotificationChannel(channel)?.importance
        override fun create(kind: NoticeKind, importance: Int) =
            manager.createNotificationChannel(NotificationChannel(kind.channel, context.getString(kind.title), importance))

        override fun delete(channel: String) = manager.deleteNotificationChannel(channel)
    }

    val switches = NoticeSwitches(PhoneStore(PrefsValues(context.getSharedPreferences("phone", Context.MODE_PRIVATE))), channels)

    init {
        switches.prepare()
    }

    fun show(kind: NoticeKind, id: Int, title: String, text: String, button: Int? = null, does: PendingIntent? = null, tag: String? = null) =
        switches.tell(kind, show = { post(kind, id, title, text, button, does, tag) }, clear = { clear(id, tag) })

    private fun post(kind: NoticeKind, id: Int, title: String, text: String, button: Int?, does: PendingIntent?, tag: String?) {
        val open = PendingIntent.getActivity(context, 0, Intent(context, MainActivity::class.java), PendingIntent.FLAG_IMMUTABLE)
        manager.notify(
            tag,
            id,
            NotificationCompat.Builder(context, kind.channel)
                .setSmallIcon(R.mipmap.ic_launcher_monochrome)
                .setContentTitle(title)
                .setContentText(text)
                .setStyle(NotificationCompat.BigTextStyle().bigText(text))
                .setContentIntent(open)
                .apply { if (button != null) addAction(0, context.getString(button), does) }
                .setAutoCancel(true)
                .build(),
        )
    }

    fun clear(id: Int, tag: String? = null) = manager.cancel(tag, id)
}
