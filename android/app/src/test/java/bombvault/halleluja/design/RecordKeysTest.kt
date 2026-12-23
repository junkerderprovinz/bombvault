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
    fun contactsOfAnAccountOnThePhoneAreLeftToItsSync() {
        val accounts = setOf("ada@example.org" to "org.example.sync")
        assertFalse(onThePhone("ada@example.org", "org.example.sync", accounts))
        assertTrue(onThePhone(null, null, accounts))
        assertTrue(onThePhone("Phone", "vendor.local", accounts))
    }
}
