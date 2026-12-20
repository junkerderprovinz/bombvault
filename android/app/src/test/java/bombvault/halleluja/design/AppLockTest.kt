package bombvault.halleluja.design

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
}
