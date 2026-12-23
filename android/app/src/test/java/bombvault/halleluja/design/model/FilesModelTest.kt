package bombvault.halleluja.design.model

import bombvault.halleluja.design.engine.EngineApi
import bombvault.halleluja.design.engine.Reply
import bombvault.halleluja.design.engine.Transport
import kotlinx.coroutines.runBlocking
import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder
import java.io.File

class FilesModelTest {
    @get:Rule
    val folder = TemporaryFolder()

    private class Engine(var sets: String = "[]") : Transport {
        val created = mutableListOf<JSONObject>()

        override suspend fun send(method: String, path: String, body: String?): Reply {
            if (path == "/api/files") return Reply(200, """{"ok":true,"fileSets":$sets}""")
            created += JSONObject(body!!)
            return Reply(200, """{"ok":true,"id":"n${created.size}"}""")
        }
    }

    @Test
    fun aFolderShowsItsNameAndWhatItHolds() = runBlocking {
        File(folder.root, "DCIM/Camera").mkdirs()
        File(folder.root, "DCIM/Camera/a.jpg").writeBytes(ByteArray(30))
        val files = FilesModel(EngineApi(Engine("""[{"id":"s1","name":"DCIM-Camera","path":"DCIM/Camera","lastBackup":9}]""")), folder.root)
        val found = files.folders().single()
        assertEquals(Folder("s1", "DCIM-Camera", "DCIM/Camera", null, 9), found)
        assertEquals("Camera", found.name)
        assertEquals(30L, files.size(found))
    }

    @Test
    fun aNewFolderGoesToTheEngineBelowSharedStorage() = runBlocking {
        val engine = Engine()
        assertTrue(FilesModel(EngineApi(engine), folder.root).add(listOf("Documents", "Arbeit"), "r1"))
        val body = engine.created.single()
        assertEquals("Documents/Arbeit", body.getString("path"))
        assertEquals("Documents-Arbeit", body.getString("name"))
        assertEquals("r1", body.getString("repo"))
    }

    @Test
    fun aFolderGoesInOnlyOnce() = runBlocking {
        val engine = Engine("""[{"id":"s1","name":"Music","path":"Music"}]""")
        assertFalse(FilesModel(EngineApi(engine), folder.root).add(listOf("Music"), "r1"))
        assertTrue(engine.created.isEmpty())
    }

    @Test
    fun theNameOfASetKeepsToWhatTheEngineAccepts() {
        assertEquals("Android-media-Bucher-und-mehr", setName(listOf("Android", "media", "Bücher und mehr"), emptySet()))
        assertEquals("Music-3", setName(listOf("Music"), setOf("Music", "Music-2")))
        assertEquals("folder", setName(listOf("写真"), emptySet()))
    }
}
