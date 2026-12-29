package bombvault.halleluja.design.model

import android.Manifest.permission.READ_CALENDAR
import android.Manifest.permission.READ_CALL_LOG
import android.Manifest.permission.READ_CONTACTS
import android.Manifest.permission.READ_SMS
import android.Manifest.permission.WRITE_CALENDAR
import android.Manifest.permission.WRITE_CALL_LOG
import android.Manifest.permission.WRITE_CONTACTS

/**
 * What the phone keeps outside of its apps, with the part the engine calls each and the [permissions] the app needs for it without root.
 * No permission lets an app write messages, see [bombvault.halleluja.design.SmsRole].
 */
enum class PhoneRecord(val engine: String, vararg permissions: String) {
    Messages("sms", READ_SMS),
    Calls("calls", READ_CALL_LOG, WRITE_CALL_LOG),
    Contacts("contacts", READ_CONTACTS, WRITE_CONTACTS),
    Calendar("calendar", READ_CALENDAR, WRITE_CALENDAR);

    val permissions: List<String> = permissions.asList()

    /** Whether an account on the phone can hold some of these. */
    val inAccounts: Boolean get() = this == Contacts || this == Calendar

    companion object {
        fun of(names: Collection<String>): Set<PhoneRecord> = entries.filter { it.engine in names }.toSet()
    }
}

/** How the row of a record looks: whether it goes into the backup and whether Android keeps it from the app. */
data class RecordSwitch(val on: Boolean, val refused: Boolean)
