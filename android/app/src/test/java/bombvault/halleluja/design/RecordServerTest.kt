package bombvault.halleluja.design

import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.File

class RecordServerTest {
    @Test
    fun aRequestNamesWhatToDoWithWhichFile() {
        val request = recordRequest("""{"verb":"export","kind":"calendar","file":"/data/app/scratch/calendar.json"}""")
        assertEquals("export", request.verb)
        assertEquals("calendar", request.kind)
        assertEquals(File("/data/app/scratch/calendar.json"), request.file)
        assertFalse(request.accounts)
    }

    @Test
    fun aRequestCanAskForWhatTheAccountsHold() {
        assertTrue(recordRequest("""{"verb":"export","kind":"contacts","file":"/f","accounts":true}""").accounts)
    }

    @Test
    fun anIncompleteRequestIsRefused() {
        for (line in listOf(null, "", "export sms", """{"verb":"export","kind":"sms"}""", """{"kind":"sms","file":"/f"}""")) {
            assertThrows(line, Exception::class.java) { recordRequest(line) }
        }
    }

    @Test
    fun theAnswerIsTheNumberOfRecords() {
        val answer = JSONObject(recordAnswer { List(12) { JSONObject() } })
        assertEquals(12 to 0, answer.getInt("count") to answer.getInt("unread"))
    }

    @Test
    fun theAnswerCountsTheAttachmentsThatCouldNotBeRead() {
        val message = JSONObject("""{"parts":[{"text":"Look"},{"ct":"image/png","unread":true},{"ct":"image/png","file":"ab12"},{"ct":"image/png","unread":true}]}""")
        val answer = JSONObject(recordAnswer { listOf(message, JSONObject()) })
        assertEquals(2 to 2, answer.getInt("count") to answer.getInt("unread"))
    }

    @Test
    fun aFullPhoneIsAnsweredWithTheBytesThatAreMissing() {
        val answer = JSONObject(recordAnswer { throw PhoneFull(2_500_000) })
        assertEquals(2_500_000, answer.getLong("missing"))
        assertTrue(answer.getString("error").isNotEmpty())
    }

    @Test
    fun aFailureIsAnsweredWithItsReasonOnOneLine() {
        val answer = recordAnswer { throw SecurityException("no\nREAD_SMS") }
        assertEquals(1, answer.lines().size)
        assertEquals("no\nREAD_SMS", JSONObject(answer).getString("error"))
        assertEquals("java.lang.IllegalStateException", JSONObject(recordAnswer { throw IllegalStateException() }).getString("error"))
    }
}
