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
        var root = true
        var folderFails = false
        private val restored get() = posts.map { it.first }.filter { it.startsWith("/api/files/sets/") }.map { if ("/s1/" in it) "DCIM" else "Doc-Arbeit" }

        override suspend fun send(method: String, path: String, body: String?): Reply = when {
            path == "/api/android/status" -> Reply(200, """{"ok":true,"root":$root,"storageAccess":true,"run":{"running":false}}""")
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
                {"id":5,"package":"a","part":"devdata","at":2000015,"bytes":5,"protected":false},
                {"id":4,"package":"a","part":"data","at":2000010,"bytes":5,"protected":false},
                {"id":3,"package":"a","part":"apk","at":2000000,"bytes":5,"protected":false},
                {"id":2,"package":"a","part":"data","at":1000010,"bytes":5,"protected":false},
                {"id":1,"package":"a","part":"apk","at":1000000,"bytes":5,"protected":false}]}""",
            )
            path == "/api/android/apps/b/versions" -> Reply(200, """{"ok":true,"versions":[{"id":6,"package":"b","part":"apk","at":2000020,"bytes":5,"protected":true}]}""")
            path == "/api/files" -> Reply(
                200,
                """{"ok":true,"fileSets":[{"id":"s1","name":"DCIM","path":"DCIM"},{"id":"s2","name":"Doc-Arbeit","path":"Doc/Arbeit"}]}""",
            )
            path == "/api/files/sets/s1/snapshots" -> Reply(200, """{"ok":true,"snapshots":[{"id":"x1","time":"1970-01-24T03:33:30Z","summary":{"total_bytes_processed":9}}]}""")
            path == "/api/files/sets/s2/snapshots" -> Reply(200, """{"ok":true,"snapshots":[{"id":"x2","time":"1970-01-24T03:33:40Z"}]}""")
            path == "/api/android/wifi" -> Reply(200, """{"ok":true,"saved":7,"lastBackup":2000000}""")
            path.startsWith("/api/android/runs") -> Reply(200, """{"ok":true,"runs":[]}""")
            path.startsWith("/api/runs") -> Reply(
                200,
                (restored.withIndex().joinToString(",", """{"ok":true,"runs":[""", "]}") { (i, name) ->
                    """{"id":"n$i","kind":"restore","domain":"files","target":"$name","status":"${if (folderFails) "failed" else "success"}","error":"no room"}"""
                }),
            )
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
        m.open(Scope.Apps)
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
        m.open(Scope.Apps)
        m.restore()
        assertEquals(listOf("/api/android/versions/1/restore", "/api/android/versions/2/restore").sorted(), engine.posts.map { it.first }.sorted())
    }

    @Test
    fun onlyTheChosenPartsGoBack() = runBlocking {
        val (m, engine) = loaded()
        m.choose(1)
        m.open(Scope.Apps)
        m.togglePart(Part.Data)
        m.restore()
        assertEquals(listOf("/api/android/versions/1/restore"), engine.posts.map { it.first })
    }

    @Test
    fun aSelectionRestoresOnlyItsApps() = runBlocking {
        val (m, engine) = loaded()
        m.open(Scope.Picked, setOf("b"))
        m.restore()
        assertEquals("b", engine.posts.single().second.getJSONArray("packages").getString(0))
    }

    @Test
    fun protectedDataIsPickedWhereRootIsThere() = runBlocking {
        val m = RestoreModel(EngineApi(Engine()), PhoneStore(MemoryValues()))
        m.refresh()
        m.open(Scope.Apps)
        assertTrue(Part.Protected in m.state.value.sheet!!.parts)
    }

    @Test
    fun withoutRootOnlyTheAppsThemselvesComeBack() = runBlocking {
        val (m, engine) = loaded(Engine().apply { root = false })
        m.open(Scope.Apps)
        assertEquals(setOf(Part.App), m.state.value.sheet!!.parts)
        m.restore()
        val parts = engine.posts.single().second.getJSONArray("parts")
        assertEquals(listOf("apk"), (0 until parts.length()).map { parts.getString(it) })
    }

    @Test
    fun onlyPartsTheBackupHoldsAreOffered() = runBlocking {
        val (m, _) = loaded()
        m.open(Scope.Picked, setOf("b"))
        assertEquals(setOf(Part.App), m.state.value.sheet!!.held)
    }

    @Test
    fun foldersComeBackOneAfterTheOtherAndToTheChosenPlace() = runBlocking {
        val (m, engine) = loaded()
        m.open(Scope.Folders)
        m.target("Download/Alt")
        m.restore()
        assertEquals(listOf("/api/files/sets/s1/restore", "/api/files/sets/s2/restore").sorted(), engine.posts.map { it.first }.sorted())
        assertTrue(engine.posts.all { it.second.getString("targetPath") == "Download/Alt" })
        assertEquals(Sheet.Phase.Done, m.state.value.sheet!!.phase)
    }

    @Test
    fun aFolderThatDoesNotComeBackIsTold() = runBlocking {
        val (m, _) = loaded(Engine().apply { folderFails = true })
        m.open(Scope.Picked, setOf("s1"))
        m.restore()
        assertEquals(Sheet.Phase.Error, m.state.value.sheet!!.phase)
        assertEquals("no room", m.state.value.sheet!!.problem)
    }

    @Test
    fun everythingCoversAppsFoldersAndTheNetworks() = runBlocking {
        val (m, engine) = loaded()
        m.open(Scope.All)
        assertEquals(5, m.state.value.sheet!!.count)
        m.restore()
        assertEquals("/api/android/wifi/restore", engine.posts.last().first)
    }

    @Test
    fun anAppCountsItsOwnBackupsOnly() = runBlocking {
        val (m, _) = loaded()
        assertEquals(listOf(0, 1), m.state.value.backupsOf("a"))
        assertEquals(listOf(0), m.state.value.backupsOf("b"))
    }
}
