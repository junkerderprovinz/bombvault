package bombvault.halleluja.design.model

import bombvault.halleluja.design.engine.EngineApi
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.File

class MoveModelTest {
    private val key = "ab12".repeat(16)
    private val typed = key.uppercase().chunked(8).joinToString(" ")

    private val phone = """{"ok":true,"phone":{"device":"Old phone","at":500,"wifi":true,
        "apps":[{"package":"a.one","label":"One","parts":["apk","data"],"at":500,"bytes":10},
                {"package":"b.two","label":"Two","parts":["data"],"at":400,"bytes":20}],
        "sets":[{"name":"BombVault_Fotos","path":"DCIM","at":500,"bytes":30},{"name":"Card","path":"","at":500,"bytes":40}],
        "settings":{"sched.min":"90","sched.wifi":"false"}}}"""

    private fun engine(root: Boolean) = FakeEngine(
        "GET /api/android/status" to """{"ok":true,"root":$root,"storage":"/storage/emulated/0","run":{}}""",
        "POST /api/repos" to """{"ok":true,"repo":{"id":"old","name":"Old","repo":"Backups"}}""",
        "POST /api/android/move/look" to phone,
        "GET /api/android/templates" to """{"ok":true,"templates":[]}""",
        "GET /api/android/move" to """{"ok":true,"move":{"running":false,"step":"files","total":1,"done":1,"installs":1,"errors":[]}}""",
    )

    private fun emptyStore() = PhoneStore(MemoryValues())

    private fun model(engine: FakeEngine, store: PhoneStore): MoveModel {
        val api = EngineApi(engine)
        return MoveModel(api, store, FilesModel(api, File("/storage/emulated/0")), "New phone", pollMs = 1)
    }

    private val volume = Volume("phone", File("/storage/emulated/0"), 0)

    @Test
    fun aKeyIsReadHoweverItIsWritten() {
        assertEquals(key, recoveryKey(typed))
        assertEquals(key, recoveryKey("\n$key "))
        assertNull(recoveryKey(key.dropLast(1)))
        assertNull(recoveryKey("one two three four five six seven eight nine ten eleven twelve"))
    }

    @Test
    fun lookingChangesNothingOnThisPhone() = runBlocking {
        val engine = engine(root = true)
        val store = emptyStore()
        val m = model(engine, store)
        m.chooseFolder(volume, listOf("Backups"), "Old")
        m.look(typed)

        assertEquals(MoveStep.Found, m.state.value.step)
        assertEquals(setOf("a.one", "b.two"), m.state.value.apps)
        assertEquals(setOf("BombVault Fotos"), m.state.value.sets)
        assertNull(store.storage)
        assertFalse(store.phoneMode)
        assertTrue(engine.bodies("POST /api/android/move").isEmpty())

        m.cancel()
        assertEquals(1, engine.sent.count { it.first == "DELETE /api/repos/old" })
    }

    @Test
    fun withoutRootOnlyAppsWithTheirInstallerAreOffered() = runBlocking {
        val m = model(engine(root = false), emptyStore())
        m.chooseFolder(volume, listOf("Backups"), "Old")
        m.look(typed)
        assertEquals(setOf("a.one"), m.state.value.apps)
        assertFalse(m.state.value.wifi)
    }

    @Test
    fun theFailuresOfALookAreToldApart() = runBlocking {
        val engine = engine(root = true)
        val m = model(engine, emptyStore())
        m.chooseFolder(volume, listOf("Backups"), "Old")

        m.look("not a key")
        assertEquals(MoveProblem.NotAKey, m.state.value.problem)
        assertTrue(engine.bodies("POST /api/android/move/look").isEmpty())

        for ((code, expected) in listOf(
            "move-wrong-key" to (MoveProblem.WrongKey to MoveStep.Key),
            "move-nothing-found" to (MoveProblem.NothingFound to MoveStep.Where),
            "move-unreachable" to (MoveProblem.Unreachable to MoveStep.Where),
        )) {
            engine.answer("POST /api/android/move/look", """{"ok":false,"code":"$code","error":"no"}""")
            m.look(typed)
            assertEquals(expected, m.state.value.problem to m.state.value.step)
        }
        assertEquals(1, engine.bodies("POST /api/repos").size)
    }

    @Test
    fun aMoveRestoresTheChoiceAndBacksUpToTheSamePlace() = runBlocking {
        val engine = engine(root = true)
        val store = emptyStore()
        val m = model(engine, store)
        m.chooseFolder(volume, listOf("Backups"), "Old")
        m.look(typed)
        m.toggleApp("b.two")
        m.start()

        val asked = engine.bodies("POST /api/android/move").single()
        assertEquals(key, asked.getString("key"))
        assertEquals("""["a.one"]""", asked.getJSONArray("apps").toString())
        val set = asked.getJSONArray("sets").getJSONObject(0)
        assertEquals("BombVault_Fotos", set.getString("name"))
        assertTrue(set.getJSONArray("excludes").toString().contains("*.mp4"))
        assertTrue(asked.getBoolean("confirm"))

        assertEquals(MoveStep.Done, m.state.value.step)
        assertNull(m.state.value.problem)
        assertEquals("old", store.storage?.repo)
        assertTrue(store.keyWritten && store.phoneMode)
        assertEquals(90, store.scheduleMinutes)
        assertEquals("old", engine.bodies("POST /api/android/templates").single().getString("repo"))

        m.cancel()
        assertEquals(0, engine.sent.count { it.first.startsWith("DELETE") })
    }

    @Test
    fun aPhoneWithBackupsOfItsOwnKeepsItsPlace() = runBlocking {
        val engine = engine(root = true)
        engine.answer("POST /api/android/move", """{"ok":false,"code":"adopt-own-backups","error":"no"}""")
        val store = phoneStore()
        val m = model(engine, store)
        m.chooseFolder(volume, listOf("Backups"), "Old")
        m.look(typed)
        m.start()
        assertEquals(MoveProblem.OwnBackups, m.state.value.problem)
        assertEquals(MoveStep.Found, m.state.value.step)
        assertEquals("r1", store.storage?.repo)
    }
}
