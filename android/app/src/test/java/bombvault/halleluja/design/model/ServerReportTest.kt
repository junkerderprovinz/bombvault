package bombvault.halleluja.design.model

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder

class ServerReportTest {
    @get:Rule
    val folder = TemporaryFolder()

    private val activity = """{"ok":true,"runs":[{"target":"nextcloud","domain":"container","status":"success","startedAt":100,"finishedAt":160}]}"""
    private val about = """{"ok":true,"kind":"container","system":"Unraid","version":"9.4.0"}"""

    private fun status(vararg domains: Pair<Boolean, String>) =
        """{"ok":true,"version":"9.3.0","domains":[${domains.joinToString(",") { (on, light) -> """{"enabled":$on,"protection":"$light"}""" }}]}"""

    @Test
    fun aServerSaysWhatItIs() {
        val report = ServerReport(50, activity, about)
        assertEquals(InstanceKind.Container, report.kind)
        assertEquals("Unraid", report.system)
        assertEquals("9.4.0", report.version)
    }

    @Test
    fun aServerWithoutTheRouteStillHasAVersion() {
        val report = ServerReport(50, activity, "404 page not found", status(true to "green"))
        assertNull(report.kind)
        assertEquals("", report.system)
        assertEquals("9.3.0", report.version)
    }

    @Test
    fun protectedCountsTheAreasThatHoldSomething() {
        val report = ServerReport(50, activity, status = status(true to "green", true to "amber", true to "", false to "red", true to "green"))
        assertEquals(Shielded(2, 3), report.shielded)
    }

    @Test
    fun aServerThatBacksUpNothingCountsNothing() {
        assertNull(ServerReport(50, activity, status = status(true to "", false to "green")).shielded)
        assertNull(ServerReport(50, activity).shielded)
    }

    @Test
    fun onlyAServerThatNamesTheFeatureChangesPhones() {
        val able = """{"ok":true,"capabilities":["pairing","phone-plan"],"domains":[]}"""
        assertTrue(ServerReport(50, activity, status = able).changesPhones)
        assertFalse(ServerReport(50, activity, status = status(true to "green")).changesPhones)
        assertFalse(ServerReport(50, activity).changesPhones)
    }

    @Test
    fun theLastReportOutlivesTheApp() {
        ServerReports(folder.root).write("s1", ServerReport(50, activity, about, status(true to "green")))
        val kept = ServerReports(folder.root).read("s1")!!
        assertEquals(50, kept.since)
        assertEquals("nextcloud", kept.view.jobs.single().name)
        assertEquals(InstanceKind.Container, kept.kind)
        assertEquals(Shielded(1, 1), kept.shielded)
    }

    @Test
    fun aServerThatIsGoneLeavesNoReport() {
        val reports = ServerReports(folder.root)
        assertNull(reports.read("s1"))
        reports.write("s1", ServerReport(50, activity))
        reports.forget("s1")
        assertNull(reports.read("s1"))
    }

    @Test
    fun aBrokenReportCountsAsNone() {
        folder.root.resolve("s1.json").writeText("{\"since\":")
        assertNull(ServerReports(folder.root).read("s1"))
    }
}
