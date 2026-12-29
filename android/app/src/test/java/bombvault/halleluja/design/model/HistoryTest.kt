package bombvault.halleluja.design.model

import bombvault.halleluja.design.engine.EngineRun
import bombvault.halleluja.design.engine.Failure
import bombvault.halleluja.design.engine.PhoneRun
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import java.time.LocalDate
import java.time.ZoneOffset

class HistoryTest {
    private val day = 86_400L

    private fun run(kind: String, at: Long, status: String) = EngineRun("i$at", kind, "files", "DCIM", status, at, at + 5, 10, Failure("no room"))

    @Test
    fun eventsAreGroupedByDayWithTheNewestFirst() {
        val days = history(listOf(BackupRun(2 * day + 60, emptyList()), BackupRun(60, emptyList())), listOf(run("restore", 2 * day + 90, "success")), emptyMap(), ZoneOffset.UTC)
        assertEquals(listOf(LocalDate.ofEpochDay(2), LocalDate.ofEpochDay(0)), days.keys.toList())
        assertTrue(days.values.first()[0] is Happened.Restore)
        assertEquals(60, (days.values.last().single() as Happened.Backup).run.at)
    }

    @Test
    fun aBackupRunShowsOnlyWhenItFailed() {
        val days = history(emptyList(), listOf(run("backup", 10, "success"), run("backup", 20, "failed"), run("backup", 30, "running")), emptyMap(), ZoneOffset.UTC)
        assertEquals(listOf<Happened>(Happened.BackupFailed(20, "DCIM", Failure("no room"))), days.values.single())
    }

    @Test
    fun aFolderThatFailedInARunIsNotToldTwice() {
        val phone = PhoneRun("p1", "backup", "failed", startedAt = 10, finishedAt = 30, failed = 1, failure = Failure("DCIM: no room", "disk-full", "DCIM"))
        val days = history(emptyList(), listOf(run("backup", 20, "failed")), emptyMap(), ZoneOffset.UTC, listOf(phone))
        assertEquals(listOf<Happened>(Happened.BackupFailed(10, "", Failure("DCIM: no room", "disk-full", "DCIM"))), days.values.single())
    }

    @Test
    fun aBackupWithAFailureShowsOnceWithItsRun() {
        val phone = PhoneRun("p1", "backup", "failed", startedAt = 10, finishedAt = 30, apps = 3, failed = 1)
        val days = history(listOf(BackupRun(25, emptyList(), by = phone)), emptyList(), emptyMap(), ZoneOffset.UTC, listOf(phone))
        assertEquals(1, (days.values.single().single() as Happened.Backup).run.by?.failed)
    }

    @Test
    fun aBackupThatFoundNothingToSaveStillShows() {
        val phone = PhoneRun("p1", "backup", "success", startedAt = 10, finishedAt = 12)
        val days = history(emptyList(), emptyList(), emptyMap(), ZoneOffset.UTC, listOf(phone))
        assertEquals(listOf(10L), days.values.flatten().map { it.at })
    }

    @Test
    fun aBackupWhoseVersionsWereDeletedSinceDoesNotShow() {
        val phone = PhoneRun("p1", "backup", "success", startedAt = 10, finishedAt = 12, bytes = 5)
        assertTrue(history(emptyList(), emptyList(), emptyMap(), ZoneOffset.UTC, listOf(phone)).isEmpty())
    }

    @Test
    fun aRunWithOneFailedAppOrFolderHasFailures() {
        val run = PhoneRun("p1", "backup", "failed", startedAt = 10, finishedAt = 30, apps = 3, failed = 1)
        assertTrue(run.hasFailures)
        assertTrue(run.copy(status = "cancelled").hasFailures)
        assertFalse(run.copy(status = "cancelled", failed = 0).hasFailures)
        assertFalse(run.copy(status = "success", failed = 0).hasFailures)
    }

    @Test
    fun aRestoreOfAppsNamesTheOneAppOrCountsThem() {
        val phone = listOf(
            PhoneRun("p2", "restore", "success", startedAt = 50, finishedAt = 60, apps = 4, bytes = 8),
            PhoneRun("p1", "restore", "success", startedAt = 10, finishedAt = 30, subject = "Notes", apps = 1, bytes = 5),
        )
        val days = history(emptyList(), emptyList(), emptyMap(), ZoneOffset.UTC, phone)
        assertEquals(listOf<Happened>(Happened.Restore(50, "", 8, true, 4), Happened.Restore(10, "Notes", 5, true, 1)), days.values.single())
    }

    @Test
    fun failedRunsOfAServerAreListedWithItsName() {
        val view = ServerView(emptyList(), listOf(ServerRun("Container", 50, 1, true), ServerRun("Dokumente", 40, 1, false)))
        assertEquals(listOf<Happened>(Happened.ServerFailed(40, "Heim", "Dokumente")), history(emptyList(), emptyList(), mapOf("Heim" to view), ZoneOffset.UTC).values.single())
    }
}
