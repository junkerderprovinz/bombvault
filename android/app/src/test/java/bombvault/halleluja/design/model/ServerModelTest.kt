package bombvault.halleluja.design.model

import bombvault.halleluja.design.Answer
import bombvault.halleluja.design.Server
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder

class ServerModelTest {
    @get:Rule
    val folder = TemporaryFolder()

    private val tower = Server("s1", "Tower", "", null, member = "s1")
    private var now = 1000L
    private var up = true

    private fun model() = ServerModel(
        { if (up) Answer(200, """{"ok":true,"runs":[{"target":"nextcloud","status":"success","startedAt":100,"finishedAt":160}]}""") else Answer(0, "not reached") },
        { _, path -> if (path.endsWith("/about")) Answer(200, """{"ok":true,"kind":"server","system":"Debian","version":"9.4.0"}""") else Answer(404, "") },
        ServerReports(folder.root),
    ) { now }

    @Test
    fun aServerThatKeepsAnsweringStaysConnectedSinceTheFirstAnswer() = runBlocking {
        model().look(tower)
        now = 5000
        val ui = model().look(tower) as ServerUi.Ready
        assertEquals(1000, ui.report.since)
        assertEquals(InstanceKind.Server, ui.report.kind)
    }

    @Test
    fun aServerThatWasAwayIsConnectedSinceItCameBack() = runBlocking {
        val m = model()
        m.look(tower)
        up = false
        m.look(tower)
        up = true
        now = 5000
        assertEquals(5000, (m.look(tower) as ServerUi.Ready).report.since)
    }

    @Test
    fun anUnreachableServerKeepsItsLastJobs() = runBlocking {
        model().look(tower)
        up = false
        val ui = model().look(tower) as ServerUi.Unreachable
        assertEquals("nextcloud", ui.last!!.view.jobs.single().name)
        assertEquals("9.4.0", ui.last.version)
    }

    @Test
    fun aServerThatNeverAnsweredHasNothingToShow() = runBlocking {
        up = false
        assertNull((model().look(tower) as ServerUi.Unreachable).last)
    }

    @Test
    fun aRouteTheServerDoesNotKnowLeavesTheRestStanding() = runBlocking {
        val report = (model().look(tower) as ServerUi.Ready).report
        assertNull(report.shielded)
        assertTrue(report.view.jobs.single().ok)
    }
}
