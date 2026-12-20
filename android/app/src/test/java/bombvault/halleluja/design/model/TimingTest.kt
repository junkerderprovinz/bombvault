package bombvault.halleluja.design.model

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test
import java.time.DayOfWeek
import java.time.LocalDateTime

class TimingTest {
    private val sunday = LocalDateTime.of(2026, 12, 20, 14, 0)

    @Test
    fun eachRhythmIsWrittenInTheEnginesWords() {
        assertEquals("daily 02:30", Timing(minutes = 150).cadence)
        assertEquals("weekly Mon,Fri 23:05", Timing(Rhythm.Weekdays, days = setOf(DayOfWeek.FRIDAY, DayOfWeek.MONDAY), minutes = 1385).cadence)
        assertEquals("everyN 3 02:00", Timing(Rhythm.Every, 3, Span.Days).cadence)
        assertEquals("everyN 14 02:00", Timing(Rhythm.Every, 2, Span.Weeks).cadence)
        assertEquals("hours 6", Timing(Rhythm.Every, 6, Span.Hours, minutes = 135).cadence)
        assertEquals("hours 48", Timing(Rhythm.Every, 48, Span.Hours).cadence)
    }

    @Test
    fun stepsOfACronLineReadAsHours() {
        assertEquals(Timing(Rhythm.Every, 6, Span.Hours, minutes = 15), Timing.of("15 */6 * * *"))
    }

    @Test
    fun aCadenceReadsBackIntoItsTiming() {
        listOf(
            Timing(minutes = 150),
            Timing(Rhythm.Weekdays, days = setOf(DayOfWeek.SUNDAY), minutes = 5),
            Timing(Rhythm.Every, 3, Span.Days),
            Timing(Rhythm.Every, 2, Span.Weeks),
            Timing(Rhythm.Every, 7, Span.Hours),
        ).forEach { assertEquals(it.cadence, Timing.of(it.cadence)?.cadence) }
        assertNull(Timing.of("off"))
        assertNull(Timing.of("0 2 1 * *"))
    }

    @Test
    fun aDailyPlanRunsNextTodayOrTomorrow() {
        assertEquals(LocalDateTime.of(2026, 12, 20, 22, 0), Timing(minutes = 22 * 60).next(sunday))
        assertEquals(LocalDateTime.of(2026, 12, 21, 2, 0), Timing().next(sunday))
    }

    @Test
    fun aPlanForDaysWaitsForTheNextOfThem() {
        assertEquals(LocalDateTime.of(2026, 12, 23, 2, 0), Timing(Rhythm.Weekdays, days = setOf(DayOfWeek.WEDNESDAY)).next(sunday))
        assertEquals(LocalDateTime.of(2026, 12, 27, 2, 0), Timing(Rhythm.Weekdays, days = setOf(DayOfWeek.SUNDAY)).next(sunday))
    }

    @Test
    fun aPlanThatCountsFromItsLastRunNamesNoTime() {
        assertNull(Timing(Rhythm.Every, 2, Span.Days).next(sunday))
    }

    @Test
    fun theLastDayStaysChosen() {
        val one = Timing(Rhythm.Weekdays, days = setOf(DayOfWeek.MONDAY))
        assertEquals(one, one.toggle(DayOfWeek.MONDAY))
        assertEquals(setOf(DayOfWeek.MONDAY, DayOfWeek.TUESDAY), one.toggle(DayOfWeek.TUESDAY).days)
    }
}
