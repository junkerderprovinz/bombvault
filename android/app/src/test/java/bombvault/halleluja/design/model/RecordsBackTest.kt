package bombvault.halleluja.design.model

import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Test

class RecordsBackTest {
    private val asked = mutableListOf<Set<PhoneRecord>>()
    private var smsAsked = 0

    private suspend fun allowed(wanted: Set<PhoneRecord>, root: Boolean = false, refused: Set<PhoneRecord> = emptySet()) = recordsToBringBack(
        wanted, root,
        ask = { asked += it; it - refused },
        askForSms = { smsAsked++; PhoneRecord.Messages !in refused },
    )

    @Test
    fun withRootAndroidIsNotAsked() = runBlocking {
        assertEquals(PhoneRecord.entries.toSet(), allowed(PhoneRecord.entries.toSet(), root = true))
        assertEquals(0, asked.size + smsAsked)
    }

    @Test
    fun theMessagesAreAskedForOnTheirOwn() = runBlocking {
        assertEquals(setOf(PhoneRecord.Messages, PhoneRecord.Calls), allowed(setOf(PhoneRecord.Messages, PhoneRecord.Calls)))
        assertEquals(listOf(setOf(PhoneRecord.Calls)), asked)
        assertEquals(1, smsAsked)
    }

    @Test
    fun onlyWhatComesBackIsAskedFor() = runBlocking {
        assertEquals(setOf(PhoneRecord.Messages), allowed(setOf(PhoneRecord.Messages)))
        assertEquals(setOf(PhoneRecord.Contacts), allowed(setOf(PhoneRecord.Contacts)))
        assertEquals(listOf(setOf(PhoneRecord.Contacts)), asked)
        assertEquals(1, smsAsked)
    }

    @Test
    fun aRefusalLeavesTheRestAsItIs() = runBlocking {
        assertEquals(setOf(PhoneRecord.Calendar), allowed(PhoneRecord.entries.toSet(), refused = PhoneRecord.entries.toSet() - PhoneRecord.Calendar))
    }
}
