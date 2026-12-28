package bombvault.halleluja.design.model

import bombvault.halleluja.design.engine.AppEntry
import bombvault.halleluja.design.engine.EngineApi
import bombvault.halleluja.design.engine.Reply
import bombvault.halleluja.design.engine.Transport
import kotlinx.coroutines.runBlocking
import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.File

class BackupModelTest {
    private class Engine : Transport {
        var root = true
        var running = false
        var access = true
        val posts = mutableListOf<Pair<String, JSONObject>>()
        var folderBackup = 700
        var engineRuns = "[]"
        var newerRuns = ""
        val apps = """[
            {"package":"a.one","label":"One","versionName":"1","system":false,"lastBackup":500,"updatedAt":900000,"bytes":10,"parts":["apk"]},
            {"package":"b.two","label":"Two","versionName":"2","system":false,"lastBackup":0,"bytes":20,"parts":[]},
            {"package":"sys.three","label":"Three","versionName":"3","system":true,"lastBackup":0,"bytes":1,"parts":[]}]"""

        fun apps() = posts.single { it.first == "/api/android/apps/backup" }.second

        override suspend fun send(method: String, path: String, body: String?): Reply = when {
            path == "/api/android/status" -> Reply(
                200,
                """{"ok":true,"root":$root,"shizuku":false,"storageAccess":$access,"storage":"/s",
                    "run":{"running":$running,"kind":"backup","total":2,"done":1,"errors":[]}}""",
            )
            path == "/api/android/apps" -> Reply(200, """{"ok":true,"apps":$apps}""")
            path.startsWith("/api/android/runs") -> Reply(
                200,
                """{"ok":true,"runs":[$newerRuns{"id":"p3","kind":"restore","status":"success"},{"id":"p2","kind":"backup","status":"running"},
                    {"id":"p1","kind":"backup","status":"success","startedAt":400,"finishedAt":760,"plan":"Every night","apps":12,"folders":2,"bytes":2048,"filesNew":38,"filesChanged":112,"filesRemoved":4}]}""",
            )
            path.startsWith("/api/runs") -> Reply(200, """{"ok":true,"runs":$engineRuns}""")
            path == "/api/files" -> Reply(200, """{"ok":true,"fileSets":[{"id":"s1","name":"DCIM","path":"DCIM","lastBackup":$folderBackup}]}""")
            method == "POST" -> {
                posts += path to JSONObject(body ?: "{}")
                Reply(200, """{"ok":true}""")
            }
            method == "PUT" -> Reply(200, """{"ok":true}""")
            else -> Reply(404, "")
        }
    }

    private fun store() = PhoneStore(MemoryValues()).also {
        it.storage = Storage("local", "x", "r1")
        it.wifi = false
    }

    private fun model(engine: Engine = Engine(), store: PhoneStore = store(), filesAllowed: () -> Boolean = { true }) =
        EngineApi(engine).let { BackupModel(it, store, FilesModel(it, File("none")), BackupNow(it, store, "My phone"), filesAllowed) } to engine

    @Test
    fun theListHoldsTheUserAppsOnly() = runBlocking {
        val (m, _) = model()
        m.refresh()
        assertEquals(listOf("a.one", "b.two"), m.state.value.apps.map { it.packageName })
    }

    @Test
    fun aBackupOfTheRecordsAloneCountsAsOne() = runBlocking {
        val engine = FakeEngine(
            "GET /api/android/status" to """{"ok":true,"storageAccess":true}""",
            "GET /api/android/apps" to """{"ok":true,"apps":[{"package":"a.one","label":"One","lastBackup":0}]}""",
            "GET /api/android/versions" to """{"ok":true,"versions":[{"id":1,"package":"sms","part":"sms","at":740}]}""",
            "GET /api/android/runs" to """{"ok":true,"runs":[{"id":"p1","kind":"backup","status":"success","startedAt":700,"finishedAt":760}]}""",
        )
        val api = EngineApi(engine)
        val m = store().let { BackupModel(api, it, FilesModel(api, File("none")), BackupNow(api, it, "My phone")) }
        m.refresh()
        assertEquals(760L, m.state.value.lastBackup)
        assertEquals(Hero.Done, m.state.value.hero)
    }

    @Test
    fun theLastBackupSaysHowLongItTookWhatChangedAndWhoStartedIt() = runBlocking {
        val (m, _) = model()
        m.refresh()
        val last = m.state.value.last!!
        assertEquals(listOf(360L, 12L, 38L, 112L, 4L), listOf(last.seconds, last.apps.toLong(), last.filesNew, last.filesChanged, last.filesRemoved))
        assertEquals("Every night", last.plan)
    }

    @Test
    fun aBackupOfAnAppThatIsGoneStillCounts() = runBlocking {
        val (m, _) = model()
        m.refresh()
        assertEquals(760L, m.state.value.lastBackup)
    }

    @Test
    fun aFolderPlanThatRanWhileTheAppWasOpenShows() = runBlocking {
        val (m, engine) = model()
        m.refresh()
        engine.folderBackup = 9000
        engine.engineRuns = """[{"id":"r2","kind":"backup","domain":"files","status":"success","startedAt":8990,"finishedAt":9000}]"""
        m.refresh()
        assertEquals(9000L, m.state.value.lastBackup)
        assertEquals(9000L, m.state.value.lastEnd)
    }

    @Test
    fun theHeroSaysDoneOnceSomethingWasBackedUp() = runBlocking {
        val (m, _) = model()
        m.refresh()
        assertEquals(Hero.Done, m.state.value.hero)
    }

    @Test
    fun theHeroSaysFailedAfterABackupThatEndedWithTheApp() = runBlocking {
        val (m, engine) = model()
        engine.newerRuns = """{"id":"p4","kind":"backup","status":"failed","startedAt":800,"finishedAt":900,"error":"interrupted"},"""
        m.refresh()
        assertEquals(Hero.Failed, m.state.value.hero)
    }

    @Test
    fun aBackupThePersonStoppedIsNoFailure() = runBlocking {
        val (m, engine) = model()
        engine.newerRuns = """{"id":"p4","kind":"backup","status":"cancelled","startedAt":800,"finishedAt":900},"""
        m.refresh()
        assertEquals(Hero.Done, m.state.value.hero)
    }

    @Test
    fun backingUpAllLeavesOutTheExcludedApps() = runBlocking {
        val store = store().also { it.excluded = setOf("b.two") }
        val (m, engine) = model(store = store)
        m.refresh()
        m.backupAll()
        val body = engine.apps()
        assertEquals("a.one", body.getJSONArray("packages").getString(0))
        assertEquals(1, body.getJSONArray("packages").length())
        assertEquals("r1", body.getString("repo"))
    }

    @Test
    fun withoutRootOnlyTheAppItselfIsBackedUp() = runBlocking {
        val (m, engine) = model(Engine().apply { root = false })
        m.refresh()
        m.backupAll()
        assertEquals(1, engine.apps().getJSONArray("parts").length())
    }

    @Test
    fun theAppsToBackUpGoAlone() = runBlocking {
        val (m, engine) = model()
        m.refresh()
        m.backup(listOf("b.two"))
        assertEquals("b.two", engine.posts.single().second.getJSONArray("packages").getString(0))
    }

    @Test
    fun anAppsPermissionsCanStayOut() = runBlocking {
        val (m, engine) = model()
        m.refresh()
        m.savePermissions("a.one", false)
        m.savePermissions("b.two", false)
        m.savePermissions("b.two", true)
        assertEquals(setOf("a.one"), m.state.value.withoutPermissions)
        m.backup(listOf("a.one"))
        assertEquals("""["a.one"]""", engine.posts.single().second.getJSONArray("withoutPermissions").toString())
    }

    @Test
    fun permissionsGoAlongWithRoot() = runBlocking {
        val (m, engine) = model()
        m.refresh()
        m.backupAll()
        val parts = engine.apps().getJSONArray("parts")
        assertEquals(listOf("apk", "data", "devdata", "extdata", "media", "perms"), (0 until parts.length()).map { parts.getString(it) })
    }

    @Test
    fun theFoldersShowBeforeTheirSizesAreCounted() = runBlocking {
        val (m, _) = model()
        m.refresh()
        assertTrue(m.state.value.loaded)
        assertEquals(listOf<Long?>(null), m.state.value.folders.map { it.bytes })
        m.measureFolders()
        m.loadFolders()
        assertEquals(listOf<Long?>(0), m.state.value.folders.map { it.bytes })
    }

    @Test
    fun theFoldersGoAlongWithTheApps() = runBlocking {
        val (m, engine) = model()
        m.loadFolders()
        m.refresh()
        m.backupAll()
        assertEquals("""["s1"]""", engine.apps().getJSONArray("folders").toString())
    }

    @Test
    fun appsWithoutABackupAndChangedAppsAreTold() = runBlocking {
        val (m, _) = model()
        m.refresh()
        assertEquals(listOf("b.two"), m.state.value.missing.map { it.packageName })
        assertEquals(listOf("a.one"), m.state.value.updated.map { it.packageName })
        m.exclude(setOf("a.one", "b.two"))
        assertTrue(m.state.value.missing.isEmpty() && m.state.value.updated.isEmpty())
    }

    @Test
    fun anAppThatCameBackInTheReleaseOfItsBackupHasNotChanged() {
        val app = AppEntry("a.one", "One", "1", false, "", lastBackup = 500, bytes = 10, parts = listOf("apk"), updatedAt = 900, versionCode = 7)
        fun changed(backedUp: Long) = BackupUi(apps = listOf(app.copy(backupVersionCode = backedUp))).updated.isNotEmpty()
        assertFalse(changed(backedUp = 7))
        assertTrue(changed(backedUp = 6))
        assertTrue(changed(backedUp = 0))
    }

    @Test
    fun takingAppsOutOfTheBackupIsRemembered() = runBlocking {
        val (m, _) = model()
        m.refresh()
        m.exclude(setOf("a.one"))
        assertEquals(listOf("b.two"), m.state.value.picked.map { it.packageName })
        m.refresh()
        assertEquals(setOf("a.one"), m.state.value.excluded)
        m.exclude(emptySet())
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
    fun filesThatAndroidKeepsBackAskForAccessEvenWhereTheEngineSeesFolders() = runBlocking {
        val engine = Engine().apply { root = false }
        var allowed = true
        val (m, _) = model(engine, filesAllowed = { allowed })
        m.refresh()
        assertFalse(m.state.value.hero == Hero.NoAccess)
        allowed = false
        m.refresh()
        assertEquals(Hero.NoAccess, m.state.value.hero)
    }

    @Test
    fun aRunningBackupShowsItsProgress() = runBlocking {
        val (m, _) = model(Engine().apply { running = true })
        m.refresh()
        assertEquals(Hero.Running, m.state.value.hero)
        assertEquals(50, m.state.value.run.percent())
    }

    @Test
    fun theBackupThatRunsIsToldApartFromTheLastOne() = runBlocking {
        val (m, _) = model()
        m.refresh()
        assertEquals("p2", m.state.value.going?.id)
        assertEquals("p1", m.state.value.last?.id)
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
