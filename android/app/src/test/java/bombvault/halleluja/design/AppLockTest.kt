package bombvault.halleluja.design

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class AppLockTest {
    @Test
    fun locksOnColdStartWhenEnabledAndDeviceSecure() {
        val lock = AppLock()
        assertTrue(lock.entered(enabled = true, secure = true, now = 0))
    }

    @Test
    fun staysOpenWhenSwitchedOff() {
        val lock = AppLock()
        assertFalse(lock.entered(enabled = false, secure = true, now = 0))
    }

    @Test
    fun staysOpenWithoutScreenLock() {
        val lock = AppLock()
        assertFalse(lock.entered(enabled = true, secure = false, now = 0))
    }

    @Test
    fun staysLockedAfterACancelledAttempt() {
        val lock = AppLock()
        lock.entered(enabled = true, secure = true, now = 0)
        assertTrue(lock.entered(enabled = true, secure = true, now = 0))
    }

    @Test
    fun opensAfterUnlockAndStaysOpenInForeground() {
        val lock = AppLock()
        lock.entered(enabled = true, secure = true, now = 0)
        lock.unlocked()
        assertFalse(lock.entered(enabled = true, secure = true, now = 0))
    }

    @Test
    fun locksAgainOnReturnFromBackground() {
        val lock = AppLock()
        lock.entered(enabled = true, secure = true, now = 0)
        lock.unlocked()
        lock.left(at = 0)
        assertTrue(lock.entered(enabled = true, secure = true, now = 61_000))
    }

    @Test
    fun leavingWhileSwitchedOffDoesNotLockOnReturn() {
        val lock = AppLock()
        lock.entered(enabled = false, secure = true, now = 0)
        lock.left(at = 0)
        assertFalse(lock.entered(enabled = false, secure = true, now = 61_000))
    }

    @Test
    fun switchingOnLocksOnlyAtTheNextReturn() {
        val lock = AppLock()
        lock.entered(enabled = false, secure = true, now = 0)
        assertFalse(lock.entered(enabled = true, secure = true, now = 0))
        lock.left(at = 0)
        assertTrue(lock.entered(enabled = true, secure = true, now = 61_000))
    }

    @Test
    fun opensWhenTheScreenLockIsRemovedWhileLocked() {
        val lock = AppLock()
        lock.entered(enabled = true, secure = true, now = 0)
        assertFalse(lock.entered(enabled = true, secure = false, now = 0))
    }

    @Test
    fun staysOpenAfterAQuickAppSwitch() {
        val lock = AppLock()
        lock.entered(enabled = true, secure = true, now = 0)
        lock.unlocked()
        lock.left(at = 10_000)
        assertFalse(lock.entered(enabled = true, secure = true, now = 69_000))
    }

    @Test
    fun locksAfterMoreThanAMinuteAway() {
        val lock = AppLock()
        lock.entered(enabled = true, secure = true, now = 0)
        lock.unlocked()
        lock.left(at = 10_000)
        assertTrue(lock.entered(enabled = true, secure = true, now = 71_000))
    }

    @Test
    fun theTimeAwayIsThePersonsChoice() {
        val lock = AppLock()
        lock.entered(enabled = true, secure = true, now = 0)
        lock.unlocked()
        lock.left(at = 0)
        assertFalse(lock.entered(enabled = true, secure = true, now = 299_000, allowed = 300_000))
        lock.left(at = 300_000)
        assertTrue(lock.entered(enabled = true, secure = true, now = 300_001, allowed = 0))
    }

    @Test
    fun aRefusalCountsOnlyWhileTheAppIsLocked() {
        val lock = AppLock()
        lock.refused()
        assertEquals(0, lock.state.refusals)
        lock.entered(enabled = true, secure = true, now = 0)
        lock.refused()
        lock.refused()
        assertEquals(2, lock.state.refusals)
        assertTrue(lock.locked)
    }

    @Test
    fun theNextQuestionStartsWithoutARefusal() {
        val lock = AppLock()
        lock.entered(enabled = true, secure = true, now = 0)
        lock.refused()
        lock.entered(enabled = true, secure = true, now = 0)
        assertEquals(0, lock.state.refusals)
        lock.refused()
        lock.unlocked()
        assertEquals(0, lock.state.refusals)
    }

    @Test
    fun eachClosingGetsAScreenOfItsOwn() {
        val lock = AppLock()
        assertEquals(0, lock.state.closings)
        lock.entered(enabled = true, secure = true, now = 0)
        lock.left(at = 0)
        lock.entered(enabled = true, secure = true, now = 61_000)
        assertEquals("still the same closing", 1, lock.state.closings)
        lock.unlocked()
        assertEquals("the screen that opens is the one that was closed", 1, lock.state.closings)
        lock.left(at = 61_000)
        lock.entered(enabled = true, secure = true, now = 122_001)
        assertEquals(2, lock.state.closings)
    }

    @Test
    fun aNewProcessLocksAgain() {
        val before = AppLock()
        before.entered(enabled = true, secure = true, now = 0)
        before.unlocked()
        assertTrue(AppLock().entered(enabled = true, secure = true, now = 1))
    }
}
