package bombvault.halleluja.design.model

import bombvault.halleluja.design.engine.AppVersion
import bombvault.halleluja.design.engine.PhoneRun
import bombvault.halleluja.design.engine.Run
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class LogicTest {
    private fun hero(
        storage: Boolean = true,
        access: Boolean = true,
        run: Run = Run(),
        last: Long = 100,
        failed: Boolean = false,
    ) = heroOf(storageChosen = storage, accessAllowed = access, run = run, lastBackup = last, lastFailed = failed)

    @Test
    fun withoutAPlaceToKeepBackupsTheHeroAsksForOne() {
        assertEquals(Hero.NoStorage, hero(storage = false, access = false))
    }

    @Test
    fun withoutAccessTheHeroAsksForIt() {
        assertEquals(Hero.NoAccess, hero(access = false))
    }

    @Test
    fun aRunningBackupShowsProgress() {
        assertEquals(Hero.Running, hero(run = Run(running = true, kind = "backup", total = 4, done = 1)))
    }

    @Test
    fun aRunningRestoreDoesNotCountAsABackup() {
        assertEquals(Hero.Done, hero(run = Run(running = true, kind = "restore")))
    }

    @Test
    fun noBackupYetIsEmpty() {
        assertEquals(Hero.Empty, hero(last = 0))
    }

    @Test
    fun aBackupCountsAsJustDoneForTenMinutes() {
        assertTrue(justBackedUp(1000, now = 1000))
        assertTrue(justBackedUp(1000, now = 1599))
        assertFalse(justBackedUp(1000, now = 1600))
        assertFalse(justBackedUp(0, now = 100))
    }

    @Test
    fun aFailedLastRunIsShownAsFailed() {
        assertEquals(Hero.Failed, hero(failed = true))
    }

    @Test
    fun percentIsTheShareOfAppsDone() {
        assertEquals(25, Run(total = 4, done = 1).percent())
        assertEquals(0, Run(total = 0, done = 0).percent())
    }

    private fun v(id: Long, pkg: String, at: Long, protect: Boolean = false) = AppVersion(id, pkg, "apk", at, 10, protect)

    @Test
    fun versionsOfOneRunFormOneBackup() {
        val runs = backupRuns(
            mapOf(
                "a" to listOf(v(3, "a", 1_000_000), v(1, "a", 100)),
                "b" to listOf(v(4, "b", 1_000_120), v(2, "b", 130)),
            ),
        )
        assertEquals(2, runs.size)
        assertEquals(listOf("a", "b"), runs[0].packages.sorted())
        assertEquals(1_000_120L, runs[0].at)
        assertEquals(listOf(3L, 4L), runs[0].versions.map { it.id }.sorted())
    }

    @Test
    fun aBackupIsProtectedWhenAnyVersionIs() {
        val runs = backupRuns(mapOf("a" to listOf(v(1, "a", 100, protect = true))))
        assertEquals(true, runs.single().protected)
    }

    @Test
    fun theNewestBackupComesFirst() {
        val runs = backupRuns(mapOf("a" to listOf(v(1, "a", 100), v(2, "a", 100_000))))
        assertEquals(listOf(100_000L, 100L), runs.map { it.at })
    }

    @Test
    fun aBackupHoldsTheNewestVersionUpToItsTime() {
        val runs = backupRuns(mapOf("a" to listOf(v(1, "a", 100), v(3, "a", 100_000)), "b" to listOf(v(2, "b", 100))))
        assertEquals(listOf(2L, 3L), runs[0].versions.map { it.id }.sorted())
        assertEquals(listOf(1L, 2L), runs[1].versions.map { it.id }.sorted())
    }

    @Test
    fun foldersBelongToTheBackupTheyWereMadeIn() {
        val folders = listOf(FolderStand("s", "DCIM", "DCIM", "x1", 160, 5), FolderStand("s", "DCIM", "DCIM", "x2", 50_000, 7))
        val runs = backupRuns(mapOf("a" to listOf(v(1, "a", 100))), folders)
        assertEquals(listOf(50_000L, 160L), runs.map { it.at })
        assertEquals("x2", runs[0].folders.single().snapshotId)
        assertEquals("x1", runs[1].folders.single().snapshotId)
        assertEquals(17L, runs[0].bytes)
    }

    @Test
    fun aNotedRunHoldsTogetherHoweverLongItTakesAndApartFromTheNext() {
        val noted = listOf(
            PhoneRun("p2", "backup", "success", startedAt = 9_300, finishedAt = 9_400),
            PhoneRun("p1", "backup", "success", startedAt = 100, finishedAt = 9_200, plan = "Every night"),
        )
        val runs = backupRuns(mapOf("a" to listOf(v(1, "a", 110), v(2, "a", 9_190), v(3, "a", 9_310))), noted = noted)
        assertEquals(listOf(9_310L, 9_190L), runs.map { it.at })
        assertEquals(listOf("", "Every night"), runs.map { it.by?.plan })
        assertEquals(9_100L, runs[1].by?.seconds)
    }

    @Test
    fun theKeyIsCutIntoGroupsOfEight() {
        assertEquals(listOf("ab12cd34", "ef567890"), keyGroups("ab12cd34ef567890"))
    }

    @Test
    fun sizesUseTheLargestFittingUnit() {
        assertEquals("0 B", sizeText(0, java.util.Locale.GERMANY))
        assertEquals("2 KB", sizeText(2048, java.util.Locale.GERMANY))
        assertEquals("681 GB", sizeText(731_000_000_000L, java.util.Locale.GERMANY))
        assertEquals("1.5 GB", sizeText(1_610_612_736L, java.util.Locale.US))
        assertEquals("1,5 GB", sizeText(1_610_612_736L, java.util.Locale.GERMANY))
    }

    @Test
    fun anInterruptedBackupCountsWhatItSavedUntilThen() {
        val cut = PhoneRun("p1", "backup", "failed", startedAt = 900, finishedAt = 5000)
        val byApp = mapOf("a" to listOf(v(1, "a", 100)), "b" to listOf(v(2, "b", 1000)))
        val folders = listOf(FolderStand("s1", "DCIM", "DCIM", "x1", 1020, 5))
        assertEquals(15L, backupRuns(byApp, folders, listOf(cut)).first().saved)
    }

    @Test
    fun aBackupIsAsLargeAsTheEngineNotedAndHasNoSizeWithoutOne() {
        val byApp = mapOf("a" to listOf(v(1, "a", 1000)))
        val run = PhoneRun("p1", "backup", "success", startedAt = 900, finishedAt = 5000, bytes = 30)
        assertEquals(30L, backupRuns(byApp, noted = listOf(run)).single().saved)
        val empty = AppVersion(1, "a", "data", 1000, 0, false)
        assertEquals(null, backupRuns(mapOf("a" to listOf(empty)), noted = listOf(run.copy(bytes = 0))).single().saved)
    }

    @Test
    fun aBackupKnowsWhatItWroteItself() {
        val byApp = mapOf("a" to listOf(v(1, "a", 1000), v(3, "a", 90_000)), "b" to listOf(v(2, "b", 1010)))
        val folders = listOf(FolderStand("s1", "DCIM", "DCIM", "x1", 90_020, 5, protected = true))
        val newest = backupRuns(byApp, folders).first()
        assertEquals(listOf(3L), newest.ownVersions.map { it.id })
        assertEquals(listOf("x1"), newest.ownFolders.map { it.snapshotId })
        assertTrue(newest.protected)
    }
}
