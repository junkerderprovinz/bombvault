package bombvault.halleluja.design.model

import bombvault.halleluja.design.engine.EngineApi
import bombvault.halleluja.design.engine.PhoneBackup
import kotlinx.coroutines.runBlocking
import bombvault.halleluja.design.engine.RemovedApp
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class CleanupModelTest {
    private val day = 86_400L

    private fun app(id: String, at: Long, pkg: String = "a.one", protected: Boolean = false, newest: Boolean = false) =
        PhoneBackup(id, at, added = 10, packageName = pkg, part = "apk", protected = protected, newest = newest)

    @Test
    fun theLatestRunAndAProtectedOneAreNotOffered() {
        val offers = cleanupOffers(
            listOf(app("new", 9 * day, newest = true), app("kept", 8 * day, protected = true), app("old", 7 * day), app("older", 6 * day)),
        )
        assertEquals(listOf(listOf("old"), listOf("older")), offers.map { it.ids })
    }

    @Test
    fun theLatestRunStaysWholeWhateverTheEngineCallsNewest() {
        assertEquals(emptyList<CleanupOffer>(), cleanupOffers(listOf(app("x", 9 * day, "a.one", newest = true), app("y", 9 * day + 60, "b.two"))))
    }

    @Test
    fun aRunOffersAllButTheOnlyBackupOfAnApp() {
        val offers = cleanupOffers(
            listOf(
                app("new", 9 * day, newest = true),
                app("old", 7 * day),
                app("gone-app", 7 * day + 30, "b.two", newest = true),
                PhoneBackup("photos", 7 * day + 60, added = 500, set = "BombVault Fotos"),
            ),
        )
        assertEquals(setOf("old", "photos"), offers.single().ids.toSet())
        assertEquals(510, offers.single().frees)
        assertEquals(1, offers.single().apps)
        assertEquals(listOf("BombVault Fotos"), offers.single().sets)
    }

    private fun row(id: String, at: Long, newest: Boolean = false) =
        """{"id":"$id","at":$at,"bytes":100,"added":10,"package":"a.one","part":"apk","protected":false,"newest":$newest}"""

    @Test
    fun theAppsThatAreGoneAreCountedWithoutOpeningTheWindow() = runBlocking {
        val engine = FakeEngine("GET /api/android/removed" to """{"ok":true,"apps":[{"package":"a.one","ids":["s1"]},{"package":"b.two","ids":["s2"]}]}""")
        val m = model(engine)
        assertNull(m.gone.value)
        m.count()
        assertEquals(2, m.gone.value)
        engine.answer("GET /api/android/removed", """{"ok":true,"apps":[]}""")
        m.count()
        assertEquals(0, m.gone.value)
    }

    private val list = """{"ok":true,"backups":[${(9 downTo 1).joinToString(",") { row("s$it", it * day, it == 9) }}]}"""
    private val idle = """{"ok":true,"cleanup":{"running":false,"percent":0,"deleted":0,"freed":null,"error":""}}"""

    private fun model(engine: FakeEngine): CleanupModel {
        val store = phoneStore()
        val api = EngineApi(engine)
        return CleanupModel(api, store, StorageRoomModel(api, store), pollMs = 1)
    }

    @Test
    fun theOldestAreChosenFirstAndDeletedWithProgress() = runBlocking {
        val engine = FakeEngine("GET /api/android/backups" to list, "GET /api/android/cleanup" to idle)
        val m = model(engine)
        m.open()
        assertEquals(CleanupUi.Phase.Choose, m.state.value.phase)
        assertEquals((1..5).map { it * day }.toSet(), m.state.value.chosen)
        assertEquals(50, m.state.value.frees)

        m.toggle(5 * day)
        engine.answer(
            "GET /api/android/cleanup",
            """{"ok":true,"cleanup":{"running":true,"step":"prune","percent":40.5,"deleted":4,"freed":null,"error":""}}""",
            """{"ok":true,"cleanup":{"running":false,"step":"prune","percent":100,"deleted":4,"freed":4096,"error":"","endedAt":9}}""",
        )
        m.start()

        assertEquals(CleanupUi.Phase.Done, m.state.value.phase)
        assertEquals(4096L, m.state.value.job.freed)
        val asked = engine.bodies("POST /api/android/cleanup").single()
        assertEquals("r1", asked.getString("repo"))
        assertEquals("""["s4","s3","s2","s1"]""", asked.getJSONArray("snapshots").toString())
        assertTrue(engine.sent.last().first == "GET /api/android/storage")
    }

    @Test
    fun aRefusalAndAFailedRunAreReported() = runBlocking {
        val engine = FakeEngine(
            "GET /api/android/backups" to list,
            "GET /api/android/cleanup" to idle,
            "POST /api/android/cleanup" to """{"ok":false,"code":"cleanup-newest","error":"the newest backup stays"}""",
        )
        val m = model(engine)
        m.open()
        m.start()
        assertEquals(CleanupProblem.HasToStay, m.state.value.problem)

        m.open()
        engine.answer("POST /api/android/cleanup", """{"ok":true,"deleting":5}""")
        engine.answer("GET /api/android/cleanup", """{"ok":true,"cleanup":{"running":false,"step":"prune","percent":10,"deleted":5,"freed":null,"error":"the disk is full"}}""")
        m.start()
        assertEquals(CleanupUi.Phase.Failed, m.state.value.phase)
        assertEquals("the disk is full", m.state.value.detail)
        assertEquals(5, m.state.value.job.deleted)
    }

    @Test
    fun nothingChosenAsksTheEngineForNothing() = runBlocking {
        val engine = FakeEngine("GET /api/android/backups" to list, "GET /api/android/cleanup" to idle)
        val m = model(engine)
        m.open()
        m.state.value.chosen.forEach(m::toggle)
        m.start()
        assertTrue(engine.bodies("POST /api/android/cleanup").isEmpty())
    }

    @Test
    fun theBackupsOfRemovedAppsAreDeletedTogether() = runBlocking {
        val engine = FakeEngine(
            "GET /api/android/removed" to """{"ok":true,"apps":[
                {"package":"a.one","label":"One","versionName":"1.2","ids":["s1","s2"],"bytes":80},{"package":"b.two","label":"b.two","versionName":"","ids":["s3"],"bytes":5}]}""",
            "GET /api/android/cleanup" to idle,
        )
        val m = model(engine)
        m.openRemoved()
        assertEquals(RemovedApp("a.one", listOf("s1", "s2"), 80, "One", "1.2"), m.state.value.removed.first())
        assertEquals(85, m.state.value.frees)
        m.start()
        val asked = engine.bodies("POST /api/android/cleanup").single()
        assertEquals("""["a.one","b.two"]""", asked.getJSONArray("packages").toString())
        assertFalse(asked.has("snapshots"))
        assertEquals(CleanupUi.Phase.Done, m.state.value.phase)
    }
}
