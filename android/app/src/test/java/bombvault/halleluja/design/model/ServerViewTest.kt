package bombvault.halleluja.design.model

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class ServerViewTest {
    private fun body(runs: String, progress: String = "[]") = """{"ok":true,"runs":$runs,"progress":$progress,"next":[]}"""

    private fun run(target: String, status: String, started: Long, finished: Long?) =
        """{"id":"$target$started","target":"$target","kind":"backup","status":"$status","startedAt":$started,"finishedAt":${finished ?: "null"}}"""

    @Test
    fun jobsAreTheTargetsWithTheirNewestRun() {
        val view = readActivity(body("[" + run("Container", "success", 200, 260) + "," + run("Container", "failed", 100, 130) + "," + run("VMs", "failed", 150, 170) + "]"))!!
        assertEquals(listOf("Container", "VMs"), view.jobs.map { it.name })
        assertTrue(view.jobs[0].ok)
        assertFalse(view.jobs[1].ok)
    }

    @Test
    fun runsKeepTheirOrderAndLength() {
        val view = readActivity(body("[" + run("Container", "success", 200, 260) + "]"))!!
        assertEquals(60L, view.runs.single().seconds)
        assertEquals(200L, view.runs.single().at)
    }

    @Test
    fun aJobStillRunningIsMarkedRunning() {
        val view = readActivity(body("[" + run("Container", "running", 200, null) + "]"))!!
        assertTrue(view.jobs.single().running)
    }

    @Test
    fun theWarningIsTheNewestFailedJob() {
        val view = readActivity(body("[" + run("Container", "success", 300, 310) + "," + run("Docs", "failed", 250, 260) + "]"))!!
        assertEquals("Docs", view.warning?.name)
    }

    @Test
    fun noWarningWhenEveryJobSucceeded() {
        assertNull(readActivity(body("[" + run("Container", "success", 300, 310) + "]"))!!.warning)
    }

    @Test
    fun somethingThatIsNotBombVaultGivesNothing() {
        assertNull(readActivity("<html>proxy error</html>"))
        assertNotNull(readActivity(body("[]")))
    }

    private fun domainRun(target: String, domain: String) =
        """{"target":"$target","domain":"$domain","kind":"backup","status":"running","startedAt":10,"finishedAt":null}"""

    @Test
    fun aWholeServerJobStartsWithoutAName() {
        val job = readActivity(body("[" + domainRun("Unraid flash", "flash") + "]"))!!.jobs.single()
        assertEquals("flash" to "", job.start)
        assertEquals("flash", job.key)
    }

    @Test
    fun aContainerJobStartsByItsName() {
        val job = readActivity(body("[" + domainRun("nextcloud", "container") + "]"))!!.jobs.single()
        assertEquals("container" to "nextcloud", job.start)
        assertEquals("container:nextcloud", job.key)
    }

    @Test
    fun aFolderJobStartsByItsName() {
        val job = readActivity(body("[" + domainRun("Docs", "files") + "]"))!!.jobs.single()
        assertEquals("files" to "Docs", job.start)
        assertEquals("files:Docs", job.key)
    }

    @Test
    fun aJobOfAnUnknownKindCannotBeStartedFromThePhone() {
        val job = readActivity(body("[" + domainRun("x", "zfs") + "]"))!!.jobs.single()
        assertNull(job.start)
        assertNull(job.key)
    }
}
