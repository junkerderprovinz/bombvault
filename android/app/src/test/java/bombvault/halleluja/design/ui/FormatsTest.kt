package bombvault.halleluja.design.ui

import org.junit.Assert.assertEquals
import org.junit.Test

class FormatsTest {
    @Test
    fun anAgeUnderAMinuteChangesWithTheNextSecond() {
        assertEquals(700L, nextAgeIn(5_300))
        assertEquals(1_000L, nextAgeIn(59_000))
    }

    @Test
    fun anOlderAgeChangesWithTheNextMinute() {
        assertEquals(60_000L, nextAgeIn(60_000))
        assertEquals(15_000L, nextAgeIn(2 * 60 * 60_000L + 45_000))
    }

    @Test
    fun aTimeAheadOfTheClockIsLookedAtAgainWithinASecond() = assertEquals(500L, nextAgeIn(-1_500))
}
