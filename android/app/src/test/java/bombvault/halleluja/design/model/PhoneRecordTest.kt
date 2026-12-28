package bombvault.halleluja.design.model

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class PhoneRecordTest {
    private val calls = setOf(PhoneRecord.Calls)
    private val none = emptySet<PhoneRecord>()

    @Test
    fun withRootTheSwitchAloneDecides() {
        val store = PhoneStore(MemoryValues()).also { it.records = calls }
        assertEquals(RecordSwitch(on = true, refused = false), store.switchOf(PhoneRecord.Calls, root = true, granted = none))
        assertFalse(store.switchOf(PhoneRecord.Contacts, root = true, granted = setOf(PhoneRecord.Contacts)).on)
    }

    @Test
    fun withoutRootARecordIsOnOnceAndroidAllowsIt() {
        val store = PhoneStore(MemoryValues())
        assertEquals(RecordSwitch(on = false, refused = false), store.switchOf(PhoneRecord.Calls, root = false, granted = none))
        assertTrue(store.switchOf(PhoneRecord.Calls, root = false, granted = calls).on)
        store.records = none
        assertFalse(store.switchOf(PhoneRecord.Calls, root = false, granted = calls).on)
    }

    @Test
    fun nobodysAccountsAreReadUntilAskedFor() {
        val store = PhoneStore(MemoryValues())
        assertEquals(none, store.accounts)
        store.accounts = setOf(PhoneRecord.Contacts)
        assertEquals(setOf(PhoneRecord.Contacts), store.accounts)
    }

    @Test
    fun aRefusedRecordSaysSoUntilItIsAllowed() {
        val store = PhoneStore(MemoryValues()).also { it.answered(asked = calls, granted = none) }
        assertEquals(RecordSwitch(on = false, refused = true), store.switchOf(PhoneRecord.Calls, root = false, granted = none))
        assertFalse(store.switchOf(PhoneRecord.Calls, root = true, granted = none).refused)
        assertEquals(RecordSwitch(on = true, refused = false), store.switchOf(PhoneRecord.Calls, root = false, granted = calls))
    }

    @Test
    fun aPermissionTakenAwayLaterStaysPartOfTheBackupUntilItIsRefused() {
        val store = PhoneStore(MemoryValues()).also { it.answered(calls, calls) }
        assertTrue(store.switchOf(PhoneRecord.Calls, root = false, granted = none).refused)
        assertEquals(calls, store.allowed)
        store.answered(asked = calls, granted = none)
        assertEquals(none, store.allowed)
    }
}
