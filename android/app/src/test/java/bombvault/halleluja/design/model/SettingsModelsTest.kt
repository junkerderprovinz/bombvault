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

class SettingsModelsTest {
    @get:Rule
    val folder = TemporaryFolder()

    private class Engine : Transport {
        val sent = mutableListOf<Triple<String, String, JSONObject>>()
        var templates = "[]"

        override suspend fun send(method: String, path: String, body: String?): Reply {
            val json = JSONObject(body ?: "{}")
            sent += Triple(method, path, json)
            return when {
                path == "/api/android/templates" && method == "GET" -> Reply(200, """{"ok":true,"templates":$templates}""")
                path == "/api/repos" && method == "POST" -> Reply(200, JSONObject().put("ok", true).put("repo", JSONObject().put("id", "r9").put("name", json.getString("name")).put("repo", json.getString("repo"))).toString())
                path == "/api/offsite/rclone-remote" -> Reply(200, """{"ok":true,"location":"rclone:nas:share"}""")
                else -> Reply(200, """{"ok":true}""")
            }
        }
    }

    @Test
    fun theScheduleIsSavedAsATemplateWithItsConditions() = runBlocking {
        val engine = Engine()
        val store = PhoneStore(MemoryValues()).also { it.scheduleMinutes = 150; it.onlyWifi = true; it.onlyCharging = false }
        ScheduleModel(EngineApi(engine), store).save()
        val (method, path, body) = engine.sent.first { it.second == "/api/android/templates" && it.first == "POST" }
        assertEquals("/api/android/templates", path)
        assertEquals("POST", method)
        assertEquals("daily 02:30", body.getString("cadence"))
        assertTrue(body.getJSONObject("conditions").getBoolean("unmeteredWifi"))
        assertFalse(body.getJSONObject("conditions").getBoolean("charging"))
    }

    @Test
    fun aSwitchedOffScheduleSavesNoCadence() = runBlocking {
        val engine = Engine()
        val store = PhoneStore(MemoryValues()).also { it.scheduleOn = false }
        ScheduleModel(EngineApi(engine), store).save()
        assertEquals("off", engine.sent.first { it.first == "POST" }.third.getString("cadence"))
    }

    @Test
    fun anExistingTemplateIsUpdatedInPlace() = runBlocking {
        val engine = Engine().apply { templates = """[{"id":"t7","name":"${ScheduleModel.NAME}","cadence":"daily 01:00"}]""" }
        val store = PhoneStore(MemoryValues())
        ScheduleModel(EngineApi(engine), store).save()
        assertTrue(engine.sent.any { it.first == "PUT" && it.second == "/api/android/templates/t7" })
        assertEquals("t7", store.templateId)
    }

    @Test
    fun aFolderIsChosenByCreatingARepositoryAtItsPath() = runBlocking {
        val root = folder.newFolder("storage")
        java.io.File(root, "Sicherungen").mkdirs()
        val engine = Engine()
        val store = PhoneStore(MemoryValues())
        val volume = Volume("handy", root, 1)
        StorageModel(EngineApi(engine), store).chooseFolder(volume, listOf("Sicherungen"), label = "Handy-Speicher/Sicherungen")
        val body = engine.sent.single { it.second == "/api/repos" }.third
        assertEquals(java.io.File(root, "Sicherungen").path.replace('\\', '/'), body.getString("repo").replace('\\', '/'))
        assertEquals(Storage("local", "Handy-Speicher/Sicherungen", "r9"), store.storage)
    }

    @Test
    fun theFolderPickerListsVisibleFoldersOnly() {
        val root = folder.newFolder("storage")
        java.io.File(root, "DCIM").mkdirs()
        java.io.File(root, ".hidden").mkdirs()
        java.io.File(root, "file.txt").writeText("x")
        assertEquals(listOf("DCIM"), FolderPicker(Volume("handy", root, 1)).children())
    }

    @Test
    fun theFolderPickerWalksIntoAFolderAndBack() {
        val root = folder.newFolder("storage")
        java.io.File(root, "A/B").mkdirs()
        val picker = FolderPicker(Volume("handy", root, 1))
        picker.enter("A")
        assertEquals(listOf("B"), picker.children())
        picker.up()
        assertEquals(emptyList<String>(), picker.path)
    }

    @Test
    fun aNewFolderIsMadeBelowThePath() {
        val root = folder.newFolder("storage")
        val picker = FolderPicker(Volume("handy", root, 1))
        picker.createFolder("Neu")
        assertEquals(listOf("Neu"), picker.children())
    }

    @Test
    fun aNetworkShareIsStoredAsARemoteAndThenAsARepository() = runBlocking {
        val engine = Engine()
        val store = PhoneStore(MemoryValues())
        StorageModel(EngineApi(engine), store).connect("smb", "NAS", mapOf("host" to "nas", "share" to "share", "user" to "anna"), "secret", folder = "BombVault")
        val remote = engine.sent.single { it.second == "/api/offsite/rclone-remote" }.third
        assertEquals("smb", remote.getString("type"))
        assertEquals("rclone:nas:share/BombVault", engine.sent.single { it.second == "/api/repos" }.third.getString("repo"))
        assertEquals("smb", store.storage!!.kind)
    }
}

class PhoneStoreFileTest {
    @Test
    fun theChoicesComeBackAndThePlaceOfTheBackupsStaysBehind() {
        val from = PhoneStore(MemoryValues()).also {
            it.theme = Theme.Dark
            it.scheduleMinutes = 150
            it.onlyWifi = false
            it.keyWritten = true
            it.excluded = setOf("a.b")
            it.setGroup("media", false)
            it.storage = Storage("local", "x", "r1")
            it.templateId = "t1"
        }
        val to = PhoneStore(MemoryValues())
        to.restore(from.snapshot())
        assertEquals(Theme.Dark, to.theme)
        assertEquals(150, to.scheduleMinutes)
        assertFalse(to.onlyWifi)
        assertTrue(to.keyWritten)
        assertEquals(setOf("a.b"), to.excluded)
        assertFalse(to.group("media"))
        assertEquals(null, to.storage)
        assertEquals("", to.templateId)
    }

    @Test
    fun aKeyOfAnotherKindIsIgnored() {
        val to = PhoneStore(MemoryValues())
        to.restore(mapOf("welcomed" to "true", "sched.min" to "not a number", "theme" to "Light"))
        assertFalse(to.welcomed)
        assertEquals(120, to.scheduleMinutes)
        assertEquals(Theme.Light, to.theme)
    }
}
