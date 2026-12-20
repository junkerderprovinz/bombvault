package bombvault.halleluja.design.model

import bombvault.halleluja.design.engine.EngineApi
import bombvault.halleluja.design.engine.EngineRefused
import bombvault.halleluja.design.engine.Run
import kotlinx.coroutines.runBlocking
import org.json.JSONArray
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Assert.fail
import org.junit.Test
import java.io.File

class BackupNowTest {
    private fun status(root: Boolean, running: Boolean = false) =
        """{"ok":true,"root":$root,"storageAccess":true,"storage":"/s","run":{"running":$running,"kind":"backup","total":4,"done":1,"errors":[]}}"""

    private fun engine(root: Boolean) = FakeEngine(
        "GET /api/android/status" to status(root),
        "GET /api/android/apps" to """{"ok":true,"apps":[{"package":"a.one","label":"One"}]}""",
        "GET /api/android/wifi" to """{"ok":true,"saved":3}""",
        "POST /api/files/sets" to """{"ok":true,"id":"set"}""",
    )

    private fun backup(engine: FakeEngine, store: PhoneStore = phoneStore()) =
        EngineApi(engine).let { BackupNow(it, store, FilesModel(it, File("/s")), "My phone", pollMs = 1) }

    private fun parts(engine: FakeEngine): JSONArray = engine.bodies("POST /api/android/apps/backup").single().getJSONArray("parts")

    @Test
    fun withRootTheNetworksGoFirstAndTheAppsWaitForThem() = runBlocking {
        val engine = engine(root = true)
        engine.answer("GET /api/android/status", status(true), status(true, running = true), status(true))
        backup(engine).start()

        assertEquals("""["apk","data","devdata","perms"]""", parts(engine).toString())
        val order = engine.sent.map { it.first }
        val wifi = order.indexOf("POST /api/android/wifi/backup")
        val apps = order.indexOf("POST /api/android/apps/backup")
        assertTrue(wifi in 0 until apps)
        assertEquals(2, order.subList(wifi, apps).count { it == "GET /api/android/status" })
        assertEquals(2, engine.bodies("POST /api/files/sets").size)
        assertEquals("My phone", engine.bodies("PUT /api/android/choices").single().getString("device"))
    }

    @Test
    fun withoutRootOnlyTheInstallersAreAskedFor() = runBlocking {
        val engine = engine(root = false)
        backup(engine).start()
        assertEquals("""["apk"]""", parts(engine).toString())
        assertTrue(engine.bodies("POST /api/android/wifi/backup").isEmpty())
    }

    @Test
    fun aRefusalReachesTheCaller() = runBlocking {
        val engine = engine(root = false)
        engine.answer("POST /api/android/apps/backup", """{"ok":false,"error":"another app run is going"}""")
        try {
            backup(engine).start()
            fail("a refused backup looked like a started one")
        } catch (e: EngineRefused) {
            assertEquals("another app run is going", e.message)
        }
    }

    @Test
    fun aPhoneWithoutAPlaceIsNotReady() {
        assertFalse(backup(engine(false), PhoneStore(MemoryValues())).ready)
        assertTrue(backup(engine(false)).ready)
    }

    private fun face(
        ready: Boolean = true,
        starting: Boolean = false,
        failed: Boolean = false,
        run: Run = Run(),
        files: Boolean = false,
        last: Long = 0,
    ) = tileFace(ready, starting, failed, run, files, last, now = 10_000)

    @Test
    fun theTileSaysWhatIsGoingOn() {
        assertEquals(TileFace.NotSetUp, face(ready = false, files = true))
        assertEquals(TileFace.Running(25), face(run = Run(running = true, kind = "backup", total = 4, done = 1)))
        assertEquals(TileFace.Running(null), face(starting = true, last = 9_990))
        assertEquals(TileFace.Running(null), face(files = true))
        assertEquals(TileFace.Failed, face(failed = true, last = 9_990))
        assertEquals(TileFace.Failed, face(run = Run(kind = "backup", errors = listOf("x")), last = 9_990))
        assertEquals(TileFace.JustNow, face(run = Run(kind = "restore", errors = listOf("x")), last = 9_990))
        assertEquals(TileFace.Last(5_000), face(last = 5_000))
        assertEquals(TileFace.Never, face())
    }
}
