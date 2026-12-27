package bombvault.halleluja.design

import org.json.JSONArray
import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class RecordKeysTest {
    private fun message(date: Int, body: String) = JSONObject().put("date", "$date").put("body", body)

    private fun contact(vararg rows: Pair<String, String>) =
        JSONObject().put("data", JSONArray(rows.map { (type, value) -> JSONObject().put("mimetype", type).put("data1", value) }))

    @Test
    fun onlyWhatIsMissingIsAddedAndEachOnce() {
        val saved = listOf(message(1, "a"), message(1, "b"), message(1, "b"), message(2, "a"))
        val missing = missingRecords(saved, listOf(message(1, "a")), keyOf(listOf("date", "body")))
        assertEquals(listOf("1b", "2a"), missing.map { it.getString("date") + it.getString("body") })
    }

    @Test
    fun aContactIsTheSameHoweverItsNumberIsWritten() {
        val a = contact(NAME_ROW to "Ada Lovelace", PHONE_ROW to "+49 (30) 123-456")
        val b = contact(PHONE_ROW to "+4930123456", NAME_ROW to "ada lovelace ", PHOTO_ROW to "")
        assertEquals(contactKey(a), contactKey(b))
        assertNotEquals(contactKey(a), contactKey(contact(NAME_ROW to "Ada Lovelace")))
    }

    @Test
    fun aContactWithoutNameNumberAndAddressIsToldByTheRest() {
        assertNotEquals(contactKey(contact("vnd.android.cursor.item/note" to "one")), contactKey(contact("vnd.android.cursor.item/note" to "two")))
    }

    @Test
    fun whatAnAccountSyncsIsLeftToIt() {
        val synced = { name: String, type: String -> name == "ada@example.org" && type == "org.example.sync" }
        assertFalse(onThePhone("ada@example.org", "org.example.sync", synced))
        assertTrue(onThePhone(null, null, synced))
        assertTrue(onThePhone("Phone", "vendor.local", synced))
    }

    @Test
    fun aLocalCalendarIsOnThePhoneWhateverSyncs() {
        assertTrue(onThePhone("Family", "LOCAL") { _, _ -> true })
    }

    private fun event(calendar: String = "Family", vararg values: Pair<String, String>) = JSONObject()
        .put("calendar", JSONObject().put("calendar_displayName", calendar))
        .put("event", JSONObject(mapOf("title" to "Dentist", "dtstart" to "1700000000000", "dtend" to "1700003600000") + values))

    @Test
    fun anEventIsTheSameWhateverElseItSays() {
        assertEquals(eventKey(event()), eventKey(event("Family", "description" to "Bring the card", "eventColor" to "-1")))
    }

    @Test
    fun eventsDifferByCalendarTitleTimeAndRule() {
        val others = listOf(
            event("Work"), event("Family", "title" to "Doctor"), event("Family", "dtstart" to "1700000000001"),
            event("Family", "dtend" to "1700007200000"), event("Family", "rrule" to "FREQ=WEEKLY"),
        )
        assertEquals(others.size, others.map(::eventKey).toSet().minus(setOf(eventKey(event()))).size)
    }

    @Test
    fun aSeriesIsToldByTheLengthOfItsEvents() {
        fun series(duration: String) = JSONObject().put("calendar", JSONObject())
            .put("event", JSONObject(mapOf("title" to "Choir", "dtstart" to "1", "rrule" to "FREQ=WEEKLY", "duration" to duration)))
        assertNotEquals(eventKey(series("P3600S")), eventKey(series("P7200S")))
    }
}
