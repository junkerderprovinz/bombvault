package bombvault.halleluja.design.model

import bombvault.halleluja.design.engine.EngineApi
import bombvault.halleluja.design.engine.Reply
import bombvault.halleluja.design.engine.Transport
import kotlinx.coroutines.runBlocking
import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test


class BackupModelTest {
    private class Engine : Transport {
        var root = true
        var running = false
        var access = true
        val posts = mutableListOf<Pair<String, JSONObject>>()
        val apps = """[
            {"package":"a.one","label":"One","versionName":"1","system":false,"lastBackup":500,"bytes":10,"parts":["apk"]},
            {"package":"b.two","label":"Two","versionName":"2","system":false,"lastBackup":0,"bytes":20,"parts":[]},
            {"package":"sys.three","label":"Three","versionName":"3","system":true,"lastBackup":0,"bytes":1,"parts":[]}]"""

        override suspend fun send(method: String, path: String, body: String?): Reply = when {
            path == "/api/android/status" -> Reply(
                200,
                """{"ok":true,"root":$root,"shizuku":false,"storageAccess":$access,"storage":"/s",
                    "run":{"running":$running,"kind":"backup","total":2,"done":1,"errors":[]}}""",
            )
            path == "/api/android/apps" -> Reply(200, """{"ok":true,"apps":$apps}""")
            method == "POST" -> {
                posts += path to JSONObject(body ?: "{}")
                Reply(200, """{"ok":true}""")
            }
            else -> Reply(404, "")
        }
    }

    private fun model(engine: Engine = Engine(), store: PhoneStore = PhoneStore(MemoryValues()).also { it.storage = Storage("local", "x", "r1") }) =
        BackupModel(EngineApi(engine), store) to engine

    @Test
    fun theListHoldsTheUserAppsOnly() = runBlocking {
        val (m, _) = model()
        m.refresh()
        assertEquals(listOf("a.one", "b.two"), m.state.value.apps.map { it.packageName })
    }

    @Test
    fun theHeroSaysDoneOnceSomethingWasBackedUp() = runBlocking {
        val (m, _) = model()
        m.refresh()
        assertEquals(Hero.Done, m.state.value.hero)
    }

    @Test
    fun backingUpAllLeavesOutTheExcludedApps() = runBlocking {
        val store = PhoneStore(MemoryValues()).also { it.storage = Storage("local", "x", "r1"); it.excluded = setOf("b.two") }
        val (m, engine) = model(store = store)
        m.refresh()
        m.backupAll()
        val (path, body) = engine.posts.single()
        assertEquals("/api/android/apps/backup", path)
        assertEquals("a.one", body.getJSONArray("packages").getString(0))
        assertEquals(1, body.getJSONArray("packages").length())
        assertEquals("r1", body.getString("repo"))
    }

    @Test
    fun withoutRootOnlyTheAppItselfIsBackedUp() = runBlocking {
        val (m, engine) = model(Engine().apply { root = false })
        m.refresh()
        m.backupAll()
        assertEquals(1, engine.posts.single().second.getJSONArray("parts").length())
    }

    @Test
    fun selectedAppsAreBackedUpAlone() = runBlocking {
        val (m, engine) = model()
        m.refresh()
        m.toggle("b.two")
        m.backupSelected()
        assertEquals("b.two", engine.posts.single().second.getJSONArray("packages").getString(0))
        assertTrue(m.state.value.selected.isEmpty())
    }

    @Test
    fun takingAppsOutOfTheBackupIsRemembered() = runBlocking {
        val (m, _) = model()
        m.refresh()
        m.toggle("a.one")
        m.excludeSelected()
        assertEquals(setOf("a.one"), m.state.value.excluded)
        m.toggle("a.one")
        m.excludeSelected()
        assertTrue(m.state.value.excluded.isEmpty())
    }

    @Test
    fun withoutAccessTheHeroAsksForIt() = runBlocking {
        val (m, _) = model(Engine().apply { access = false; root = false })
        m.refresh()
        assertEquals(Hero.NoAccess, m.state.value.hero)
        assertFalse(m.state.value.apps.isEmpty())
    }

    @Test
    fun aRunningBackupShowsItsProgress() = runBlocking {
        val (m, _) = model(Engine().apply { running = true })
        m.refresh()
        assertEquals(Hero.Running, m.state.value.hero)
        assertEquals(50, m.state.value.run.percent())
    }

    @Test
    fun permissionsGoAlongWhenThePhoneGroupIsOn() = runBlocking {
        val (m, engine) = model()
        m.refresh()
        m.backupAll(apps = true, perms = true)
        val parts = engine.posts.single().second.getJSONArray("parts")
        assertEquals(listOf("apk", "data", "devdata", "perms"), (0 until parts.length()).map { parts.getString(it) })
    }

    @Test
    fun permissionsAloneLeaveTheAppsOut() = runBlocking {
        val (m, engine) = model()
        m.refresh()
        m.backupAll(apps = false, perms = true)
        val parts = engine.posts.single().second.getJSONArray("parts")
        assertEquals(listOf("perms"), (0 until parts.length()).map { parts.getString(it) })
    }

    @Test
    fun aCancelWhileAppsRunReachesTheEngine() = runBlocking {
        val (m, engine) = model(Engine().apply { running = true })
        m.refresh()
        m.cancel()
        assertTrue(engine.posts.any { it.first == "/api/android/cancel" })
    }

    @Test
    fun aCancelWithNothingRunningAsksNothing() = runBlocking {
        val (m, engine) = model()
        m.refresh()
        m.cancel()
        assertTrue(engine.posts.isEmpty())
    }
}
