package bombvault.halleluja.design.model

import bombvault.halleluja.design.engine.EngineApi
import bombvault.halleluja.design.engine.Failure
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Test
import java.time.DayOfWeek

class BackupWatchTest {
    private val day = 24 * 3600L
    private var now = 100 * day
    private val said = mutableListOf<BackupAlarm?>()

    private fun run(id: String, status: String, daysAgo: Long, kind: String = "backup", error: String = "") =
        """{"id":"$id","kind":"$kind","status":"$status","startedAt":${100 * day - daysAgo * day},"finishedAt":${100 * day - daysAgo * day},"error":"$error"}"""

    private fun engine(vararg runs: String) = FakeEngine("GET /api/android/runs" to answer(*runs))

    private fun answer(vararg runs: String) = """{"ok":true,"runs":[${runs.joinToString(",")}]}"""

    private fun watch(engine: FakeEngine, store: PhoneStore = phoneStore()) = BackupWatch(EngineApi(engine), store, { said += it }) { now }

    @Test
    fun aFailedBackupIsToldOnceWithItsReason() = runBlocking {
        val store = phoneStore()
        val engine = engine(run("2", "failed", 0, error = "DCIM: no room"), run("1", "success", 1))
        watch(engine, store).check()
        watch(engine, store).check()
        assertEquals(listOf(BackupAlarm.Failed("2", Failure("DCIM: no room"))), said)
    }

    @Test
    fun theNextBackupThatWorksTakesTheWarningBack() = runBlocking {
        val engine = engine(run("2", "failed", 0))
        val watch = watch(engine)
        watch.check()
        engine.answer("GET /api/android/runs", answer(run("3", "running", 0), run("2", "failed", 0)))
        watch.check()
        assertEquals(1, said.size)
        engine.answer("GET /api/android/runs", answer(run("3", "success", 0), run("2", "failed", 0)))
        watch.check()
        assertEquals(null, said.last())
        assertEquals(2, said.size)
    }

    @Test
    fun aStoppedBackupAndAFailedRestoreAreNoReasonToWarn() = runBlocking {
        watch(engine(run("3", "failed", 0, kind = "restore"), run("2", "cancelled", 0), run("1", "success", 1))).check()
        assertEquals(emptyList<BackupAlarm?>(), said)
    }

    @Test
    fun aDailyPlanIsOverdueTwoDaysAfterItsTurn() = runBlocking {
        watch(engine(run("1", "success", 2))).check()
        assertEquals(emptyList<BackupAlarm?>(), said)
        watch(engine(run("1", "success", 4))).check()
        assertEquals(listOf(BackupAlarm.Overdue(96 * day)), said)
    }

    @Test
    fun aRarePlanMayRestAsLongAsItSays() = runBlocking {
        val store = phoneStore().also { it.timing = Timing(Rhythm.Every, 2, Span.Weeks) }
        watch(engine(run("1", "success", 15)), store).check()
        assertEquals(emptyList<BackupAlarm?>(), said)
        watch(engine(run("1", "success", 17)), store).check()
        assertEquals(1, said.size)
    }

    @Test
    fun withoutAPlanNothingIsOverdue() = runBlocking {
        watch(engine(run("1", "success", 40)), phoneStore().also { it.scheduleOn = false }).check()
        assertEquals(emptyList<BackupAlarm?>(), said)
    }

    @Test
    fun aPhoneThatNeverGotABackupIsToldAfterDays() = runBlocking {
        val store = phoneStore()
        watch(engine(), store).check()
        assertEquals(emptyList<BackupAlarm?>(), said)
        now += 4 * day
        watch(engine(), store).check()
        assertEquals(listOf(BackupAlarm.Overdue(0)), said)
    }

    @Test
    fun aPhoneThatIsNotSetUpIsLeftAlone() = runBlocking {
        val engine = engine(run("2", "failed", 0))
        watch(engine, PhoneStore(MemoryValues())).check()
        assertEquals(emptyList<BackupAlarm?>(), said)
        assertEquals(0, engine.sent.size)
    }

    @Test
    fun aPlanRestsAtMostUntilItsNextDay() {
        assertEquals(1, Timing().restDays)
        assertEquals(1, Timing(Rhythm.Every, 6, Span.Hours).restDays)
        assertEquals(3, Timing(Rhythm.Every, 49, Span.Hours).restDays)
        assertEquals(14, Timing(Rhythm.Every, 2, Span.Weeks).restDays)
        assertEquals(3, Timing(Rhythm.Weekdays).restDays)
        assertEquals(7, Timing(Rhythm.Weekdays, days = setOf(DayOfWeek.SUNDAY)).restDays)
    }
}
