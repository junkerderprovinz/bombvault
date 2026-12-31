package bombvault.halleluja.design.engine

import kotlinx.coroutines.runBlocking
import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Assert.fail
import org.junit.Test

class EngineApiTest {
    private class Fake(private val answers: Map<String, Reply>) : Transport {
        val sent = mutableListOf<Triple<String, String, String?>>()

        override suspend fun send(method: String, path: String, body: String?): Reply {
            sent += Triple(method, path, body)
            return answers["$method $path"] ?: Reply(404, "")
        }
    }

    private fun api(vararg answers: Pair<String, String>): Pair<EngineApi, Fake> {
        val fake = Fake(answers.associate { (k, v) -> k to Reply(200, v) })
        return EngineApi(fake) to fake
    }

    @Test
    fun statusReadsAccessAndTheRunInProgress() = runBlocking {
        val (api, _) = api(
            "GET /api/android/status" to """{"ok":true,"root":true,"shizuku":false,"storageAccess":true,"storage":"/storage/emulated/0",
                "run":{"running":true,"kind":"backup","total":4,"done":1,"current":"Notizblock","fresh":1,"errors":[]}}""",
        )
        val status = api.status()
        assertTrue(status.root)
        assertFalse(status.shizuku)
        assertTrue(status.storageAccess)
        assertEquals(Run(running = true, kind = "backup", total = 4, done = 1, current = "Notizblock"), status.run)
    }

    @Test
    fun appsKeepTheLastBackupAndTheSize() = runBlocking {
        val (api, _) = api(
            "GET /api/android/apps" to """{"ok":true,"apps":[
                {"package":"a.b","label":"Alpha","versionName":"1.0","system":false,"icon":"icons/a.b.png","lastBackup":1700000000,"bytes":2048,"parts":["apk","data"]},
                {"package":"c.d","label":"Beta","versionName":"2.1","system":true,"lastBackup":0,"bytes":0,"parts":[]}]}""",
        )
        val apps = api.apps()
        assertEquals(listOf("a.b", "c.d"), apps.map { it.packageName })
        assertEquals(1_700_000_000L, apps[0].lastBackup)
        assertEquals(listOf("apk", "data"), apps[0].parts)
        assertTrue(apps[1].system)
    }

    @Test
    fun theVersionsNameTheToolsAndStayEmptyForOneThatDidNotAnswer() = runBlocking {
        val (api, _) = api(
            "GET /api/versions" to
                """{"ok":true,"versions":{"bombvault":"10.9.5","restic":"0.20.0","rclone":null,"libraries":[{"name":"age","version":"v1.2.1"},{"name":"Adiantum","version":"v1.1.1"}]}}""",
        )
        assertEquals(Versions("0.20.0", "", mapOf("age" to "1.2.1", "Adiantum" to "1.1.1")), api.versions())
    }

    @Test
    fun anEngineThatNamesNoLibrariesLeavesTheListEmpty() = runBlocking {
        val (api, _) = api("GET /api/versions" to """{"ok":true,"versions":{"bombvault":"10.9.5","restic":"0.20.0","rclone":"1.77.0"}}""")
        assertEquals(Versions("0.20.0", "1.77.0", emptyMap()), api.versions())
    }

    @Test
    fun aRefusalCarriesTheEnginesWords() = runBlocking {
        val (api, _) = api("GET /api/android/apps" to """{"ok":false,"error":"no storage"}""")
        try {
            api.apps()
            fail("expected a refusal")
        } catch (e: EngineRefused) {
            assertEquals("no storage", e.message)
        }
    }

    @Test
    fun startingABackupSendsPackagesPartsAndTheRepository() = runBlocking {
        val (api, fake) = api("POST /api/android/apps/backup" to """{"ok":true,"started":true}""")
        api.backup(listOf("a.b", "c.d"), listOf("apk", "data"), repo = "r1")
        val body = org.json.JSONObject(fake.sent.single().third!!)
        assertEquals(listOf("a.b", "c.d"), (0 until 2).map { body.getJSONArray("packages").getString(it) })
        assertEquals("r1", body.getString("repo"))
        assertEquals(2, body.getJSONArray("parts").length())
    }

    @Test
    fun versionsComeNewestFirstWithTheirProtection() = runBlocking {
        val (api, _) = api(
            "GET /api/android/apps/a.b/versions" to """{"ok":true,"versions":[
                {"id":7,"package":"a.b","part":"apk","at":200,"bytes":10,"note":"","protected":true},
                {"id":6,"package":"a.b","part":"apk","at":100,"bytes":10,"note":"","protected":false}]}""",
        )
        val versions = api.versions("a.b")
        assertEquals(listOf(7L, 6L), versions.map { it.id })
        assertTrue(versions[0].protected)
    }

    @Test
    fun versionsOfEveryAppSayWhichReleaseTheyHold() = runBlocking {
        val (api, _) = api(
            "GET /api/android/versions" to """{"ok":true,"versions":[
                {"id":7,"package":"a.b","part":"apk","at":200,"bytes":10,"label":"Alpha","versionName":"2.1","versionCode":21}]}""",
        )
        val version = api.allVersions().single()
        assertEquals(Triple("Alpha", "2.1", 21L), Triple(version.label, version.versionName, version.versionCode))
    }

    @Test
    fun chosenBackupsComeBackInOneRequest() = runBlocking {
        val (api, fake) = api("POST /api/android/apps/restore" to """{"ok":true,"started":true}""")
        api.restoreVersions(listOf(7, 9), deviceIds = true)
        val body = org.json.JSONObject(fake.sent.single().third!!)
        assertEquals(listOf(7L, 9L), (0 until 2).map { body.getJSONArray("versions").getLong(it) })
        assertTrue(body.getBoolean("ssaid"))
    }

    @Test
    fun foldersOfThePhoneGoToTheEngineRelativeToItsStorage() = runBlocking {
        val (api, fake) = api(
            "GET /api/android/status" to """{"ok":true,"storage":"/storage/emulated/0"}""",
            "POST /api/repos" to """{"ok":true,"repo":{"id":"r1"}}""",
            "POST /api/files/sets" to """{"ok":true,"id":"s1"}""",
            "GET /api/files" to """{"ok":true,"fileSets":[{"id":"s1","name":"BombVault_Fotos"},{"id":"s2","name":"my_own"}]}""",
        )
        api.createRepo("Phone", "/storage/emulated/0/Backups")
        api.createRepo("NAS", "sftp:me@nas:/backups")
        api.createFileSet("BombVault Fotos", "/storage/emulated/0/DCIM", emptyList(), "r1")

        val repos = fake.sent.filter { it.second == "/api/repos" }.map { org.json.JSONObject(it.third!!).getString("repo") }
        assertEquals(listOf("Backups", "sftp:me@nas:/backups"), repos)
        val set = org.json.JSONObject(fake.sent.last().third!!)
        assertEquals("BombVault_Fotos" to "DCIM", set.getString("name") to set.getString("path"))
        assertEquals(listOf("BombVault Fotos", "my_own"), api.fileSets().map { it.name })
    }

    @Test
    fun aBackupIsChangedAsAWhole() = runBlocking {
        val (api, fake) = api("PATCH /api/android/backup" to """{"ok":true}""")
        api.changeBackup("run1", listOf(4, 5), mapOf("s1" to "x1"), note = "Before the trip", protected = true)
        val body = JSONObject(fake.sent.single().third!!)
        assertEquals("run1", body.getString("run"))
        assertEquals("[4,5]", body.getJSONArray("versions").toString())
        assertEquals("s1", body.getJSONArray("folders").getJSONObject(0).getString("set"))
        assertEquals("x1", body.getJSONArray("folders").getJSONObject(0).getString("snapshot"))
        assertEquals("Before the trip", body.getString("note"))
        assertTrue(body.getBoolean("protected"))
    }

    @Test
    fun aCheckNamesItsPlaceAndSaysHowItWent() = runBlocking {
        val (api, fake) = api(
            "POST /api/android/check" to """{"ok":true}""",
            "GET /api/android/check?repo=r1" to """{"ok":true,"check":{"running":false,"repo":"r1","damaged":true,"error":"pack 1a is damaged","endedAt":9},"last":{"at":9,"damaged":true},"auto":true,"percent":30}""",
        )
        api.startCheck("r1")
        assertEquals("""{"repo":"r1"}""", fake.sent.single().third)
        assertEquals(PlaceCheck(CheckJob(repo = "r1", damaged = true, failure = Failure("pack 1a is damaged"), endedAt = 9), LastCheck(9, true), percent = 30), api.check("r1"))
    }

    @Test
    fun aRunNamesTheReasonsItKnowsByCode() = runBlocking {
        val (api, _) = api(
            "GET /api/android/status" to """{"ok":true,"run":{"running":false,"errors":["DCIM: gone","reboot failed"],"failures":[{"code":"set-path-missing","item":"DCIM","error":"DCIM: gone"}]}}""",
            "GET /api/android/runs?limit=50" to """{"ok":true,"runs":[{"id":"2","error":"SMS: full","errorCode":"phone-full","errorItem":"sms","errorCount":512},{"id":"1","error":""}]}""",
        )
        assertEquals(listOf(Failure("DCIM: gone", "set-path-missing", "DCIM"), Failure("reboot failed")), api.status().run.failures)
        assertEquals(listOf(Failure("SMS: full", "phone-full", "sms", 512), null), api.phoneRuns().map { it.failure })
    }

    @Test
    fun aFolderBackupSaysWhetherItIsProtected() = runBlocking {
        val (api, _) = api("GET /api/files/sets/s1/snapshots" to """{"ok":true,"snapshots":[{"id":"x1","time":"1970-01-01T00:00:09Z","tags":["fileset:DCIM","protected"]},{"id":"x2","time":"1970-01-01T00:00:08Z"}]}""")
        assertEquals(listOf(true, false), api.snapshots("s1").map { it.protected })
    }
}
