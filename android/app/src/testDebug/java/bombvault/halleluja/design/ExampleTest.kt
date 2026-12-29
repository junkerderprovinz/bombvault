package bombvault.halleluja.design

import bombvault.halleluja.design.engine.EngineApi
import bombvault.halleluja.design.model.BackupModel
import bombvault.halleluja.design.model.BackupNow
import bombvault.halleluja.design.model.FilesModel
import bombvault.halleluja.design.model.Hero
import bombvault.halleluja.design.model.RestoreModel
import bombvault.halleluja.design.model.ScheduleModel
import bombvault.halleluja.design.model.ServerReport
import bombvault.halleluja.design.model.ThisPhone
import bombvault.halleluja.design.model.phoneStore
import bombvault.halleluja.design.model.readActivity
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.File

class ExampleTest {
    private val now = 1_790_000_000L
    private val example = Example(now)
    private val api = EngineApi(example)
    private val store = phoneStore()

    @Test
    fun thePhoneIsBackedUp() = runBlocking {
        val model = BackupModel(api, store, FilesModel(api, File("none")), BackupNow(api, store, "Phone"))
        model.refresh()
        val ui = model.state.value
        assertNull(ui.problem)
        assertEquals(Hero.Done, ui.hero)
        assertEquals(7, ui.apps.size)
        assertTrue(ui.lastBackup in now - 2 * 24 * 3600..now)
    }

    @Test
    fun everyNightIsABackupToComeBackTo() = runBlocking {
        val model = RestoreModel(api, store, ThisPhone(34, listOf("arm64-v8a")))
        model.refresh()
        assertNull(model.state.value.problem)
        assertEquals(14, model.state.value.runs.size)
    }

    @Test
    fun theNextBackupIsToCome() = runBlocking {
        assertTrue(ScheduleModel(api, store).nextRun()!! > now)
    }

    @Test
    fun theBackupsWereCheckedSomeDaysAgo() = runBlocking {
        val check = api.check("")
        assertTrue(check.auto)
        assertFalse(check.last!!.damaged)
        assertTrue(now - check.last!!.at in 4 * 24 * 3600L..7 * 24 * 3600L)
    }

    @Test
    fun noMoveFromAnOldPhoneIsUnderWay() = runBlocking {
        assertFalse(api.move().running)
    }

    @Test
    fun bothServersSayWhatTheyAre() = example.servers.forEach {
        val report = ServerReport(now, example.activity(it), example.about(it), example.status(it))
        assertNotNull(report.kind)
        assertNotNull(report.shielded)
    }

    @Test
    fun bothServersReportGoodRuns() = example.servers.forEach { assertTrue(readActivity(example.activity(it))!!.runs.all { run -> run.ok }) }
}
