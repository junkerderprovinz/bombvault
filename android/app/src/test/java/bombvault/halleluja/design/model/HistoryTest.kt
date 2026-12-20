package bombvault.halleluja.design.model

import bombvault.halleluja.design.engine.EngineRun
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import java.time.LocalDate
import java.time.ZoneOffset

class HistoryTest {
    private val day = 86_400L

    private fun run(kind: String, at: Long, status: String) = EngineRun("i$at", kind, "files", "DCIM", status, at, at + 5, 10, "no room")

    @Test
    fun eventsAreGroupedByDayWithTheNewestFirst() {
        val days = history(listOf(BackupRun(2 * day + 60, emptyList()), BackupRun(60, emptyList())), listOf(run("restore", 2 * day + 90, "success")), emptyMap(), ZoneOffset.UTC)
        assertEquals(listOf(LocalDate.ofEpochDay(2), LocalDate.ofEpochDay(0)), days.keys.toList())
        assertTrue(days.values.first()[0] is Happened.Restore)
        assertEquals(1, (days.values.last().single() as Happened.Backup).index)
    }

    @Test
    fun aBackupRunShowsOnlyWhenItFailed() {
        val days = history(emptyList(), listOf(run("backup", 10, "success"), run("backup", 20, "failed"), run("backup", 30, "running")), emptyMap(), ZoneOffset.UTC)
        assertEquals(listOf<Happened>(Happened.BackupFailed(20, "DCIM", "no room")), days.values.single())
    }

    @Test
    fun failedRunsOfAServerAreListedWithItsName() {
        val view = ServerView(emptyList(), listOf(ServerRun("Container", 50, 1, true), ServerRun("Dokumente", 40, 1, false)))
        assertEquals(listOf<Happened>(Happened.ServerFailed(40, "Heim", "Dokumente")), history(emptyList(), emptyList(), mapOf("Heim" to view), ZoneOffset.UTC).values.single())
    }
}
