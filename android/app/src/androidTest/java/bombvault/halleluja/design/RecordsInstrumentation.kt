package bombvault.halleluja.design

import android.app.Activity
import android.app.Instrumentation
import android.net.LocalSocket
import android.net.LocalSocketAddress
import android.net.Uri
import android.os.Bundle
import android.provider.CalendarContract
import android.provider.CallLog
import android.provider.ContactsContract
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
            "clear" -> targetContext.contentResolver.delete(table(kind), null, null)
            "occurrences" -> occurrences(asked.getString("from")!!.toLong(), asked.getString("to")!!.toLong())
            "sms-app" -> if (SmsRole.held(targetContext)) targetContext.packageName else Telephony.Sms.getDefaultSmsPackage(targetContext)
            "sms-begin" -> SmsRole.begin(targetContext)
            "sms-end" -> SmsRole.end(targetContext)
            else -> request(JSONObject().put("verb", verb).put("kind", kind).put("file", asked.getString("file")))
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

    private fun table(kind: String): Uri = when (kind) {
        "sms" -> Telephony.Sms.CONTENT_URI
        "calls" -> CallLog.Calls.CONTENT_URI
        // Without this Android only marks a contact as deleted.
        "contacts" -> ContactsContract.RawContacts.CONTENT_URI.buildUpon().appendQueryParameter(ContactsContract.CALLER_IS_SYNCADAPTER, "true").build()
        "calendar" -> CalendarContract.Calendars.CONTENT_URI
        else -> error("unknown records $kind")
    }

    /** How many events the calendar shows between two times. */
    private fun occurrences(from: Long, to: Long): Int =
        CalendarContract.Instances.query(targetContext.contentResolver, arrayOf(CalendarContract.Instances.EVENT_ID), from, to).use { it.count }
}
