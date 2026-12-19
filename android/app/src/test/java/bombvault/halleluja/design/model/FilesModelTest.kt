package bombvault.halleluja.design.model

import bombvault.halleluja.design.engine.EngineApi
import bombvault.halleluja.design.engine.Reply
import bombvault.halleluja.design.engine.Transport
import kotlinx.coroutines.runBlocking
import org.json.JSONObject
import org.junit.Assert.assertEquals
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

        override suspend fun send(method: String, path: String, body: String?): Reply = when {
            path == "/api/files" -> Reply(200, """{"ok":true,"fileSets":$sets}""")
            path == "/api/files/sets" && method == "POST" -> {
                created += JSONObject(body!!)
                Reply(200, """{"ok":true,"id":"n${created.size}"}""")
            }
            else -> Reply(200, """{"ok":true}""")
        }
    }

    private fun file(path: String, size: Int) = File(folder.root, path).also {
        it.parentFile.mkdirs()
        it.writeBytes(ByteArray(size))
    }

    @Test
    fun photosAndVideosAreToldApartByTheirEnding() {
        file("DCIM/Camera/a.JPG", 10)
        file("DCIM/Camera/b.heic", 20)
        file("DCIM/Camera/c.mp4", 100)
        file("DCIM/Camera/notes.txt", 5)
        val stats = FilesModel(EngineApi(Engine()), folder.root).media()
        assertEquals(MediaStats(photos = 2, photoBytes = 30, videos = 1, videoBytes = 100), stats)
    }

    @Test
    fun onlyTheFoldersThatExistAreOffered() {
        file("Documents/x.pdf", 7)
        File(folder.root, "Download").mkdirs()
        val found = FilesModel(EngineApi(Engine()), folder.root).folders()
        assertEquals(listOf("Documents", "Download"), found.map { it.name })
        assertEquals(7L, found.first().bytes)
    }

    @Test
    fun theVideoSetLeavesPhotosOutAndTheOtherWayRound() {
        val m = FilesModel(EngineApi(Engine()), folder.root)
        assertTrue("*.mp4" in m.photoSet().excludes)
        assertTrue("*.jpg" in m.videoSet().excludes)
    }

    @Test
    fun aSetThatExistsIsNotCreatedAgain() = runBlocking {
        val engine = Engine("""[{"id":"s1","name":"${FilesModel.PHOTOS}","path":"/x"}]""")
        val m = FilesModel(EngineApi(engine), folder.root)
        val sets = m.ensure(listOf(m.photoSet(), m.videoSet()), "r1")
        assertEquals(listOf("s1", "n1"), sets.map { it.id })
        assertEquals(1, engine.created.size)
        assertEquals("r1", engine.created.single().getString("repo"))
    }
}
