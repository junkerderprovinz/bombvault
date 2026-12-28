package bombvault.halleluja.design

import android.content.ContentProviderOperation
import android.content.ContentUris
import android.content.ContentValues
import android.database.Cursor
import android.net.Uri
import android.provider.CalendarContract
import android.provider.CalendarContract.Attendees
import android.provider.CalendarContract.Calendars
import android.provider.CalendarContract.Events
import android.provider.CalendarContract.Reminders
import org.json.JSONArray
import org.json.JSONObject
import java.util.UUID

/**
 * The events of the calendars that live on the phone alone, and with [accounts] those of the others too. Each comes with its calendar, its
 * reminders and attendees, and a series also with the occurrences that were moved or cancelled. All of them come back into calendars of
 * the phone.
 */
internal class Appointments(private val phone: RecordAccess, private val accounts: Boolean) : RecordSource {
    private val provider = phone.provider(CalendarContract.AUTHORITY)

    private class Event(val id: Long, val calendar: Long, val series: Long?, val record: JSONObject)

    /** A local calendar that takes events in, with the account Android wants to hear for it. */
    private class Home(val id: Long, val account: String)

    override fun read(): List<JSONObject> {
        val synced = phone.synced(CalendarContract.AUTHORITY)
        return events { accounts || onThePhone(it.text(Calendars.ACCOUNT_NAME), it.text(Calendars.ACCOUNT_TYPE), synced) }
    }

    override fun add(saved: List<JSONObject>): Int {
        val missing = missingRecords(saved, events { true }, ::eventKey)
        val homes = HashMap<String, Home>()
        for (record in missing) {
            val calendar = record.getJSONObject("calendar")
            val name = calendar.optString(Calendars.CALENDAR_DISPLAY_NAME)
            provider.applyBatch(insertion(record, homes.getOrPut(name) { localCalendar(name) ?: newCalendar(name, calendar) }))
        }
        return missing.size
    }

    /** The events in the calendars that [wanted] takes by their row. */
    private fun events(wanted: (Cursor) -> Boolean): List<JSONObject> {
        val calendars = provider.rows(Calendars.CONTENT_URI, null, "_id") { if (wanted(it)) it.id("_id") to it.json(CALENDAR_COLUMNS) else null }.filterNotNull().toMap()
        val events = provider.rows(Events.CONTENT_URI, "deleted=0", "_id", read = ::event).filter { it.calendar in calendars }
        val byId = events.associateBy { it.id }
        for ((part, uri, columns) in PARTS) {
            provider.rows(uri, null, "event_id") { row -> byId[row.id("event_id")]?.record?.getJSONArray(part)?.put(row.json(columns)) }
        }
        val (changed, own) = events.partition { it.series in byId }
        own.forEach { it.record.put("calendar", calendars[it.calendar]).put("exceptions", JSONArray()) }
        changed.forEach { byId.getValue(it.series!!).record.getJSONArray("exceptions").put(it.record) }
        return own.mapNotNull { if (it.series == null) it.record else alone(it.record) }
    }

    private fun event(row: Cursor): Event {
        val event = row.json(EVENT_COLUMNS)
        // Android keeps a length for a series and an end for a single event, though not every app does.
        if (event.has(Events.RRULE) || event.has(Events.RDATE)) {
            event.remove(Events.DTEND)
        } else {
            event.remove(Events.DURATION)
            if (!event.has(Events.DTEND)) event.putOpt(Events.DTEND, row.text(Events.LAST_DATE))
        }
        val record = JSONObject().put("event", event)
        PARTS.forEach { (part) -> record.put(part, JSONArray()) }
        return Event(row.id("_id"), row.id(Events.CALENDAR_ID), row.text(Events.ORIGINAL_ID)?.toLong(), record)
    }

    /** The occurrence of a series that is gone as an event of its own, or null for a cancelled one. */
    private fun alone(record: JSONObject): JSONObject? {
        val event = record.getJSONObject("event")
        if (event.optInt(Events.STATUS) == Events.STATUS_CANCELED) return null
        event.remove(Events.ORIGINAL_INSTANCE_TIME)
        event.remove(Events.ORIGINAL_ALL_DAY)
        return record
    }

    private fun insertion(record: JSONObject, home: Home): ArrayList<ContentProviderOperation> {
        val all = ArrayList<ContentProviderOperation>()
        fun insert(one: JSONObject, event: ContentProviderOperation.Builder) {
            val at = all.size
            all += event.withValues(one.getJSONObject("event").values()).withValue(Events.CALENDAR_ID, home.id).build()
            for ((part, uri) in PARTS) {
                one.getJSONArray(part).objects.mapTo(all) {
                    ContentProviderOperation.newInsert(uri.within(home.account)).withValues(it.values()).withValueBackReference("event_id", at).build()
                }
            }
        }

        val events = Events.CONTENT_URI.within(home.account)
        val changed = record.getJSONArray("exceptions").objects
        // Android finds the changed occurrences of a series by its sync ID, also in a calendar that nothing syncs.
        val series = if (changed.isEmpty()) null else UUID.randomUUID().toString()
        insert(record, ContentProviderOperation.newInsert(events).withValue(Events._SYNC_ID, series))
        for (one in changed) {
            insert(
                one,
                ContentProviderOperation.newInsert(events).withYieldAllowed(true)
                    .withValue(Events.ORIGINAL_SYNC_ID, series).withValueBackReference(Events.ORIGINAL_ID, 0),
            )
        }
        return all
    }

    private fun localCalendar(name: String): Home? =
        provider.rows(Calendars.CONTENT_URI, "${Calendars.ACCOUNT_TYPE}='$LOCAL_ACCOUNT'", "_id") { row ->
            Home(row.id("_id"), row.text(Calendars.ACCOUNT_NAME).orEmpty()).takeIf { row.text(Calendars.CALENDAR_DISPLAY_NAME) == name }
        }.firstNotNullOfOrNull { it }

    private fun newCalendar(name: String, saved: JSONObject): Home {
        val account = saved.optString(Calendars.ACCOUNT_NAME).ifEmpty { name }
        val values = ContentValues().apply {
            put(Calendars.ACCOUNT_NAME, account)
            put(Calendars.ACCOUNT_TYPE, LOCAL_ACCOUNT)
            put(Calendars.OWNER_ACCOUNT, account)
            put(Calendars.NAME, saved.optString(Calendars.NAME).ifEmpty { name })
            put(Calendars.CALENDAR_DISPLAY_NAME, name)
            put(Calendars.CALENDAR_COLOR, saved.optInt(Calendars.CALENDAR_COLOR))
            put(Calendars.CALENDAR_ACCESS_LEVEL, Calendars.CAL_ACCESS_OWNER)
            put(Calendars.VISIBLE, 1)
            put(Calendars.SYNC_EVENTS, 1)
        }
        val made = provider.insert(Calendars.CONTENT_URI.within(account), values) ?: error("Android made no calendar $name")
        return Home(ContentUris.parseId(made), account)
    }

    /** Android lets only a sync adapter make calendars and tie occurrences to a series. For a local account any app may pass as one. */
    private fun Uri.within(account: String): Uri = buildUpon()
        .appendQueryParameter(CalendarContract.CALLER_IS_SYNCADAPTER, "true")
        .appendQueryParameter(Calendars.ACCOUNT_NAME, account)
        .appendQueryParameter(Calendars.ACCOUNT_TYPE, LOCAL_ACCOUNT)
        .build()

    private fun Cursor.text(column: String): String? = getString(getColumnIndexOrThrow(column))

    private fun Cursor.id(column: String): Long = getLong(getColumnIndexOrThrow(column))

    private companion object {
        val CALENDAR_COLUMNS = listOf(Calendars.NAME, Calendars.CALENDAR_DISPLAY_NAME, Calendars.CALENDAR_COLOR, Calendars.ACCOUNT_NAME, Calendars.ACCOUNT_TYPE)
        val EVENT_COLUMNS = listOf(
            Events.TITLE, Events.DESCRIPTION, Events.EVENT_LOCATION, Events.EVENT_COLOR, Events.STATUS, Events.DTSTART, Events.DTEND, Events.DURATION,
            Events.EVENT_TIMEZONE, Events.EVENT_END_TIMEZONE, Events.ALL_DAY, Events.ACCESS_LEVEL, Events.AVAILABILITY, Events.RRULE, Events.RDATE,
            Events.EXRULE, Events.EXDATE, Events.ORIGINAL_INSTANCE_TIME, Events.ORIGINAL_ALL_DAY, Events.HAS_ATTENDEE_DATA, Events.ORGANIZER,
            Events.GUESTS_CAN_MODIFY, Events.GUESTS_CAN_INVITE_OTHERS, Events.GUESTS_CAN_SEE_GUESTS, Events.CUSTOM_APP_PACKAGE, Events.CUSTOM_APP_URI,
            Events.UID_2445,
        )

        /** What hangs on an event, by its name in the record. */
        val PARTS = listOf(
            Triple("reminders", Reminders.CONTENT_URI, listOf(Reminders.MINUTES, Reminders.METHOD)),
            Triple(
                "attendees", Attendees.CONTENT_URI,
                listOf(
                    Attendees.ATTENDEE_NAME, Attendees.ATTENDEE_EMAIL, Attendees.ATTENDEE_RELATIONSHIP, Attendees.ATTENDEE_TYPE, Attendees.ATTENDEE_STATUS,
                    Attendees.ATTENDEE_IDENTITY, Attendees.ATTENDEE_ID_NAMESPACE,
                ),
            ),
        )
    }
}
