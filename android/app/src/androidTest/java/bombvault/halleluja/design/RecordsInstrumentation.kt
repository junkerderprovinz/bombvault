package bombvault.halleluja.design

import android.accounts.Account
import android.accounts.AccountManager
import android.app.Activity
import android.app.Instrumentation
import android.content.ContentProviderOperation
import android.content.ContentUris
import android.content.ContentValues
import android.net.LocalSocket
import android.net.LocalSocketAddress
import android.net.Uri
import android.os.Bundle
import android.provider.CalendarContract
import android.provider.CalendarContract.Calendars
import android.provider.CalendarContract.Events
import android.provider.CallLog
import android.provider.ContactsContract
import android.provider.ContactsContract.CommonDataKinds.StructuredName
import android.provider.ContactsContract.RawContacts
import android.provider.Telephony
import org.json.JSONObject

/**
 * Lets scripts/test-phone-records.sh speak to the app as its engine does. It
 * runs in the app's own process and with its permissions, and prints what came
 * back as "answer".
 */
class RecordsInstrumentation : Instrumentation() {
    private lateinit var asked: Bundle

    override fun onCreate(arguments: Bundle) {
        super.onCreate(arguments)
        asked = arguments
        start()
    }

    override fun onStart() {
        val kind = asked.getString("kind").orEmpty()
        val answer = when (val verb = asked.getString("verb")) {
            "clear" -> tables(kind).sumOf { targetContext.contentResolver.delete(it, null, null) }
            "occurrences" -> occurrences(asked.getString("from")!!.toLong(), asked.getString("to")!!.toLong())
            "sms-app" -> if (SmsRole.held(targetContext)) targetContext.packageName else Telephony.Sms.getDefaultSmsPackage(targetContext)
            "sms-begin" -> SmsRole.begin(targetContext)
            "sms-end" -> SmsRole.end(targetContext)
            "mms-unfinished" -> addUnfinishedMms()
            "account-begin" -> accounts.addAccountExplicitly(ACCOUNT, null, null).also { if (kind == "contacts") addContact() else addEvent() }
            "account-end" -> accounts.removeAccountExplicitly(ACCOUNT)
            else -> request(
                JSONObject().put("verb", verb).put("kind", kind).put("file", asked.getString("file")).put("accounts", asked.containsKey("accounts")),
            )
        }
        finish(Activity.RESULT_OK, Bundle().apply { putString("answer", "$answer") })
    }

    private fun request(line: JSONObject): String = RecordServer.open(targetContext).use {
        LocalSocket().use { socket ->
            socket.connect(LocalSocketAddress(RecordServer.name(targetContext)))
            socket.outputStream.write("$line\n".toByteArray())
            socket.inputStream.bufferedReader().readLine()
        }
    }

    private fun tables(kind: String): List<Uri> = when (kind) {
        "sms" -> listOf(Telephony.Sms.CONTENT_URI, Telephony.Mms.CONTENT_URI)
        "calls" -> listOf(CallLog.Calls.CONTENT_URI)
        // Without this Android only marks a contact as deleted.
        "contacts" -> listOf(RawContacts.CONTENT_URI.buildUpon().appendQueryParameter(ContactsContract.CALLER_IS_SYNCADAPTER, "true").build())
        "calendar" -> listOf(Calendars.CONTENT_URI)
        else -> error("unknown records $kind")
    }

    /** Adds a draft, a message on its way out, one that failed and one that waits to be downloaded, by their box and type. */
    private fun addUnfinishedMms() = listOf(3 to 128, 4 to 128, 5 to 128, 1 to 130).forEachIndexed { i, (box, type) ->
        val message = ContentValues().apply {
            put(Telephony.Mms.DATE, 1_700_000_500 + i)
            put(Telephony.Mms.MESSAGE_BOX, box)
            put(Telephony.Mms.MESSAGE_TYPE, type)
        }
        checkNotNull(targetContext.contentResolver.insert(Telephony.Mms.CONTENT_URI, message))
    }

    private val accounts get() = AccountManager.get(targetContext)

    private fun addContact() {
        val contact = ContentProviderOperation.newInsert(RawContacts.CONTENT_URI)
            .withValue(RawContacts.ACCOUNT_NAME, ACCOUNT.name).withValue(RawContacts.ACCOUNT_TYPE, ACCOUNT.type).build()
        val name = ContentProviderOperation.newInsert(ContactsContract.Data.CONTENT_URI)
            .withValueBackReference(StructuredName.RAW_CONTACT_ID, 0)
            .withValue(StructuredName.MIMETYPE, StructuredName.CONTENT_ITEM_TYPE)
            .withValue(StructuredName.DISPLAY_NAME, "Grace Hopper").build()
        targetContext.contentResolver.applyBatch(ContactsContract.AUTHORITY, arrayListOf(contact, name))
    }

    private fun addEvent() {
        val asSync = Calendars.CONTENT_URI.buildUpon()
            .appendQueryParameter(CalendarContract.CALLER_IS_SYNCADAPTER, "true")
            .appendQueryParameter(Calendars.ACCOUNT_NAME, ACCOUNT.name)
            .appendQueryParameter(Calendars.ACCOUNT_TYPE, ACCOUNT.type)
            .build()
        val calendar = ContentValues().apply {
            put(Calendars.ACCOUNT_NAME, ACCOUNT.name)
            put(Calendars.ACCOUNT_TYPE, ACCOUNT.type)
            put(Calendars.OWNER_ACCOUNT, ACCOUNT.name)
            put(Calendars.NAME, "Work")
            put(Calendars.CALENDAR_DISPLAY_NAME, "Work")
            put(Calendars.CALENDAR_COLOR, 0xFF0099CC.toInt())
            put(Calendars.CALENDAR_ACCESS_LEVEL, Calendars.CAL_ACCESS_OWNER)
        }
        val made = checkNotNull(targetContext.contentResolver.insert(asSync, calendar))
        val event = ContentValues().apply {
            put(Events.CALENDAR_ID, ContentUris.parseId(made))
            put(Events.TITLE, "Meeting")
            put(Events.DTSTART, 1_700_000_000_000)
            put(Events.DTEND, 1_700_003_600_000)
            put(Events.EVENT_TIMEZONE, "UTC")
        }
        checkNotNull(targetContext.contentResolver.insert(Events.CONTENT_URI, event))
    }

    /** How many events the calendar shows between two times. */
    private fun occurrences(from: Long, to: Long): Int =
        CalendarContract.Instances.query(targetContext.contentResolver, arrayOf(CalendarContract.Instances.EVENT_ID), from, to).use { it.count }

    private companion object {
        /** Of the kind that the manifest of the test APK declares. */
        val ACCOUNT = Account("grace@example.org", "bombvault.halleluja.design.test")
    }
}
