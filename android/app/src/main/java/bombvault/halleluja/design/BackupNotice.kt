package bombvault.halleluja.design

import android.content.Context
import android.text.format.DateUtils
import bombvault.halleluja.design.engine.EngineApi
import bombvault.halleluja.design.engine.EngineRefused
import bombvault.halleluja.design.engine.LastCheck
import bombvault.halleluja.design.engine.LoopbackTransport
import bombvault.halleluja.design.model.BackupAlarm
import bombvault.halleluja.design.model.BackupWatch
import bombvault.halleluja.design.model.DamageWatch
import bombvault.halleluja.design.model.NoticeKind
import bombvault.halleluja.design.model.PhoneStore
import bombvault.halleluja.design.model.PrefsValues
import kotlinx.coroutines.runBlocking

/** The notifications that say a backup failed or stays away, with a button that starts one, and that a check found damage. */
class BackupNotice(private val context: Context, private val notices: Notices) {
    private val api = EngineApi(LoopbackTransport())
    private val store = PhoneStore(PrefsValues(context.getSharedPreferences("phone", Context.MODE_PRIVATE)))
    private val watch = BackupWatch(api, store, ::say)
    private val damage = DamageWatch(api, store, ::sayDamage)

    fun check() = try {
        runBlocking {
            watch.check()
            damage.check()
        }
    } catch (_: EngineRefused) {
        // The next beat of the service asks again.
    }

    fun clear() = notices.clear(NOTIFICATION)

    private fun say(alarm: BackupAlarm?) = when (alarm) {
        null -> clear()
        is BackupAlarm.Failed -> show(NoticeKind.Failed, R.string.notice_failed, alarm.reason?.let(context::reason) ?: context.getString(R.string.ui_hero_failed_sub))
        is BackupAlarm.Overdue -> show(
            NoticeKind.Overdue, R.string.notice_overdue,
            if (alarm.last == 0L) context.getString(R.string.notice_never) else context.getString(R.string.notice_last, day(context, alarm.last)),
        )
    }

    private fun sayDamage(check: LastCheck?) = if (check == null) {
        notices.clear(DAMAGE)
    } else {
        notices.show(
            NoticeKind.Damaged, DAMAGE, context.getString(R.string.notice_damaged),
            context.getString(R.string.notice_damaged_sub, day(context, check.at)),
        )
    }

    private fun show(kind: NoticeKind, title: Int, text: String) =
        notices.show(kind, NOTIFICATION, context.getString(title), text, R.string.ui_try_again, EngineService.backUpIntent(context))

    private companion object {
        const val NOTIFICATION = 8
        const val DAMAGE = 10
    }
}

internal fun day(context: Context, at: Long): String = DateUtils.formatDateTime(context, at * 1000, DateUtils.FORMAT_SHOW_DATE)
