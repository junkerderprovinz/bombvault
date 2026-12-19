package bombvault.halleluja.design.model

import bombvault.halleluja.design.engine.EngineApi
import bombvault.halleluja.design.engine.Reply
import bombvault.halleluja.design.engine.Transport
import kotlinx.coroutines.runBlocking
import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class RestoreModelTest {
    private class Engine : Transport {
        val posts = mutableListOf<Pair<String, JSONObject>>()

        override suspend fun send(method: String, path: String, body: String?): Reply = when {
            path == "/api/android/status" -> Reply(200, """{"ok":true,"root":true,"storageAccess":true,"run":{"running":false}}""")
            path == "/api/android/apps" -> Reply(
                200,
                """{"ok":true,"apps":[
                {"package":"a","label":"Alpha","lastBackup":2000000,"parts":["apk","data"]},
                {"package":"b","label":"Beta","lastBackup":2000000,"parts":["apk"]},
                {"package":"c","label":"Never","lastBackup":0,"parts":[]}]}""",
            )
            path == "/api/android/apps/a/versions" -> Reply(
                200,
                """{"ok":true,"versions":[
                {"id":4,"package":"a","part":"data","at":2000010,"bytes":5,"protected":false},
                {"id":3,"package":"a","part":"apk","at":2000000,"bytes":5,"protected":false},
                {"id":2,"package":"a","part":"data","at":1000010,"bytes":5,"protected":false},
                {"id":1,"package":"a","part":"apk","at":1000000,"bytes":5,"protected":false}]}""",
            )
            path == "/api/android/apps/b/versions" -> Reply(200, """{"ok":true,"versions":[{"id":6,"package":"b","part":"apk","at":2000020,"bytes":5,"protected":true}]}""")
            method == "POST" -> {
                posts += path to JSONObject(body ?: "{}")
                Reply(200, """{"ok":true}""")
            }
            else -> Reply(404, "")
        }
    }

    private suspend fun loaded(engine: Engine = Engine()) = RestoreModel(EngineApi(engine), PhoneStore(MemoryValues())).also { it.refresh() } to engine

    @Test
    fun backupsAreTheRunsOfTheAppsThatWereBackedUp() = runBlocking {
        val (m, _) = loaded()
        assertEquals(2, m.state.value.runs.size)
        assertEquals(listOf("a", "b"), m.state.value.runs[0].packages.sorted())
        assertTrue(m.state.value.runs[0].protected)
    }

    @Test
    fun theNewestBackupIsChosenAtFirst() = runBlocking {
        val (m, _) = loaded()
        assertEquals(0, m.state.value.chosen)
    }

    @Test
    fun restoringTheNewestBackupAsksTheEngineForTheLatest() = runBlocking {
        val (m, engine) = loaded()
        m.open(all = true)
        m.restore()
        val (path, body) = engine.posts.single()
        assertEquals("/api/android/apps/restore", path)
        assertEquals(2, body.getJSONArray("packages").length())
        assertEquals(Sheet.Phase.Done, m.state.value.sheet!!.phase)
    }

    @Test
    fun anOlderBackupRestoresTheVersionsOfItsRun() = runBlocking {
        val (m, engine) = loaded()
        m.choose(1)
        m.open(all = true)
        m.restore()
        assertEquals(listOf("/api/android/versions/1/restore", "/api/android/versions/2/restore").sorted(), engine.posts.map { it.first }.sorted())
    }

    @Test
    fun onlyTheChosenPartsGoBack() = runBlocking {
        val (m, engine) = loaded()
        m.choose(1)
        m.open(all = true)
        m.togglePart(Part.Data)
        m.restore()
        assertEquals(listOf("/api/android/versions/1/restore"), engine.posts.map { it.first })
    }

    @Test
    fun aSelectionRestoresOnlyItsApps() = runBlocking {
        val (m, engine) = loaded()
        m.toggle("b")
        m.open(all = false)
        m.restore()
        assertEquals("b", engine.posts.single().second.getJSONArray("packages").getString(0))
    }

    @Test
    fun protectedDataIsPickedWhereRootIsThere() = runBlocking {
        val m = RestoreModel(EngineApi(Engine()), PhoneStore(MemoryValues()))
        m.refresh()
        m.open(all = true)
        assertTrue(Part.Protected in m.state.value.sheet!!.parts)
    }
}
