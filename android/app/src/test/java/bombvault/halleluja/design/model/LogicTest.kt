package bombvault.halleluja.design.model

import bombvault.halleluja.design.engine.AppVersion
import bombvault.halleluja.design.engine.Run
import org.junit.Assert.assertEquals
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
    fun aFailedLastRunIsShownAsFailed() {
        assertEquals(Hero.Failed, hero(failed = true))
    }

    @Test
    fun percentIsTheShareOfAppsDone() {
        assertEquals(25, Run(total = 4, done = 1).percent())
        assertEquals(0, Run(total = 0, done = 0).percent())
    }

    @Test
    fun dailyCadenceNamesTheTime() {
        assertEquals("daily 02:30", cadenceOf(Repeat.Daily, 150))
        assertEquals("everyN 2 02:00", cadenceOf(Repeat.EveryTwoDays, 120))
        assertEquals("weekly Sun 23:30", cadenceOf(Repeat.Weekly, 23 * 60 + 30))
    }

    @Test
    fun aCadenceReadsBackIntoItsParts() {
        assertEquals(Repeat.Daily to 150, readCadence("daily 02:30"))
        assertEquals(Repeat.EveryTwoDays to 120, readCadence("everyN 2 02:00"))
        assertEquals(Repeat.Weekly to 1410, readCadence("weekly Sun 23:30"))
        assertEquals(null, readCadence("off"))
    }

    @Test
    fun timeStepsWrapAroundMidnight() {
        assertEquals(0, stepTime(23 * 60 + 30, 30))
        assertEquals(23 * 60 + 30, stepTime(0, -30))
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
    fun aFolderBelowTheSharedStorageIsTheRepositoryPath() {
        assertEquals("/storage/emulated/0/Sicherungen/BombVault", repoPath("/storage/emulated/0", listOf("Sicherungen", "BombVault")))
        assertEquals("/storage/emulated/0", repoPath("/storage/emulated/0", emptyList()))
    }

    @Test
    fun theKeyIsCutIntoGroupsOfEight() {
        assertEquals(listOf("ab12cd34", "ef567890"), keyGroups("ab12cd34ef567890"))
    }

    @Test
    fun sizesUseTheLargestFittingUnit() {
        assertEquals("0 B", sizeText(0, java.util.Locale.GERMANY))
        assertEquals("2,0 KB", sizeText(2048, java.util.Locale.GERMANY))
        assertEquals("1,5 GB", sizeText(1_610_612_736L, java.util.Locale.GERMANY))
    }
}
