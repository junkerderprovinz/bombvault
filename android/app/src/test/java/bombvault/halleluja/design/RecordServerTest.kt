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
        assertEquals(12, JSONObject(recordAnswer { 12 }).getInt("count"))
    }

    @Test
    fun aFailureIsAnsweredWithItsReasonOnOneLine() {
        val answer = recordAnswer { throw SecurityException("no\nREAD_SMS") }
        assertEquals(1, answer.lines().size)
        assertEquals("no\nREAD_SMS", JSONObject(answer).getString("error"))
        assertEquals("java.lang.IllegalStateException", JSONObject(recordAnswer { throw IllegalStateException() }).getString("error"))
    }
}
