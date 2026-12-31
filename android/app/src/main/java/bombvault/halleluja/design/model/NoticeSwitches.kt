package bombvault.halleluja.design.model

import android.app.NotificationManager

/** What the phone sends notifications about, each kind through a [channel] of its own that starts out as loud as [importance]. */
enum class NoticeKind(val channel: String, val importance: Int = NotificationManager.IMPORTANCE_DEFAULT) {
    Failed("failed"),
    Overdue("overdue"),
    Damaged("damaged"),
    Comeback("comeback"),
    Changed("changed", NotificationManager.IMPORTANCE_LOW),
}

/** What Android holds about the app's notifications, where a person can block all of them or a single channel. */
interface NoticeChannels {
    val allowed: Boolean

    /** How loud [channel] is, or null when there is none of that name. */
    fun importance(channel: String): Int?
    fun create(kind: NoticeKind, importance: Int)
    fun delete(channel: String)
}

/** What a person has to allow in Android before a notice can show. */
enum class NoticeBlock { App, Channel }

/** Which kinds of notices reach the person: those switched on in the app that Android lets through. */
class NoticeSwitches(private val store: PhoneStore, private val channels: NoticeChannels) {
    /** Gives every kind its channel. One that all kinds shared passes on how loud it was, or that it was off, and goes. */
    fun prepare() {
        val shared = channels.importance(SHARED)
        for (kind in NoticeKind.entries) {
            channels.create(kind, kind.importance)
            // Android switches a channel back on at the importance it was first created with, so lowering it is a second step.
            if (shared != null) channels.create(kind, shared)
        }
        if (shared != null) channels.delete(SHARED)
    }

    fun isOn(kind: NoticeKind): Boolean = kind in store.notices && blockOf(kind) == null

    /** Switches [kind] in the app and returns what Android still blocks about one that was switched on. */
    fun switch(kind: NoticeKind, on: Boolean): NoticeBlock? {
        store.notices = if (on) store.notices + kind else store.notices - kind
        return if (on) blockOf(kind) else null
    }

    /** Shows a notice of [kind], or takes back the one in its place while the kind is off. */
    fun tell(kind: NoticeKind, show: () -> Unit, clear: () -> Unit) = if (isOn(kind)) show() else clear()

    private fun blockOf(kind: NoticeKind): NoticeBlock? = when {
        !channels.allowed -> NoticeBlock.App
        channels.importance(kind.channel) == NotificationManager.IMPORTANCE_NONE -> NoticeBlock.Channel
        else -> null
    }

    private companion object {
        const val SHARED = "backups"
    }
}
