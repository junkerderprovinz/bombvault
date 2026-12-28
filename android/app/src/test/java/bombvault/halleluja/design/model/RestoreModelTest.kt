package bombvault.halleluja.design.model

import bombvault.halleluja.design.engine.EngineApi
import bombvault.halleluja.design.engine.Reply
import bombvault.halleluja.design.engine.Transport
import kotlinx.coroutines.runBlocking
import org.json.JSONArray
import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertSame
import org.junit.Assert.assertTrue
import org.junit.Test

class RestoreModelTest {
    private val here = ThisPhone(34, listOf("arm64-v8a"))

    private class Engine : Transport {
        val posts = mutableListOf<Pair<String, JSONObject>>()
        var root = true
        var records = true
        var folderFails = false
        var appErrors = emptyList<String>()
        var onPost = {}
        var gone = ""
        private val restored get() = posts.map { it.first }.filter { it.startsWith("/api/files/sets/") }.map { if ("/s1/" in it) "DCIM" else "Doc-Arbeit" }

        override suspend fun send(method: String, path: String, body: String?): Reply = when {
            path == "/api/android/status" -> Reply(200, """{"ok":true,"root":$root,"records":$records,"storageAccess":true,"run":{"running":false,"errors":${JSONArray(appErrors)}}}""")
            path == "/api/android/apps" -> Reply(
                200,
                """{"ok":true,"apps":[
                {"package":"a","label":"Alpha","versionCode":2,"lastBackup":2000000,"parts":["apk","data"]},
                {"package":"b","label":"Beta","versionCode":1,"lastBackup":2000000,"parts":["apk"]},
                {"package":"c","label":"Never","lastBackup":0,"parts":[]}]}""",
            )
            path == "/api/android/versions" -> Reply(
                200,
                """{"ok":true,"versions":[$gone
                {"id":9,"package":"wifi","part":"wifi","at":2000030,"bytes":5},
                {"id":12,"package":"sms","part":"sms","at":2000031,"bytes":5},
                {"id":11,"package":"sms","part":"sms","at":1000031,"bytes":5},
                {"id":10,"package":"calls","part":"calls","at":2000032,"bytes":5},
                {"id":6,"package":"b","part":"apk","at":2000020,"bytes":5,"protected":true,"versionName":"3.0","versionCode":3},
                {"id":5,"package":"a","part":"devdata","at":2000015,"bytes":5,"protected":false},
                {"id":4,"package":"a","part":"data","at":2000010,"bytes":5,"protected":false},
                {"id":3,"package":"a","part":"apk","at":2000000,"bytes":5,"protected":false,"versionName":"2.0","versionCode":2},
                {"id":2,"package":"a","part":"data","at":1000010,"bytes":5,"protected":false},
                {"id":1,"package":"a","part":"apk","at":1000000,"bytes":5,"protected":false,"versionName":"1.0","versionCode":1}]}""",
            )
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
                onPost()
                Reply(200, """{"ok":true}""")
            }
            else -> Reply(404, "")
        }
    }

    private fun JSONObject.ids() = getJSONArray("versions").let { ids -> (0 until ids.length()).map { ids.getLong(it) }.sorted() }

    private suspend fun loaded(engine: Engine = Engine()) = RestoreModel(EngineApi(engine), PhoneStore(MemoryValues()), here).also { it.refresh() } to engine

    @Test
    fun aBackupIsFoundAgainByItsTime() = runBlocking {
        val (m, _) = loaded()
        val older = m.state.value.runs[1]
        m.chooseAt(older.at)
        assertEquals(1, m.state.value.chosen)
        assertSame(older, m.state.value.runAt(older.at))
        m.chooseAt(7)
        assertEquals(1, m.state.value.chosen)
        assertNull(m.state.value.runAt(7))
    }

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
    fun restoringAppsBringsTheirBackupsBackInOneRun() = runBlocking {
        val (m, engine) = loaded()
        m.open(Scope.Apps)
        m.restore()
        val (path, body) = engine.posts.single()
        assertEquals("/api/android/apps/restore", path)
        assertEquals(listOf(3L, 4L, 5L, 6L), body.ids())
        assertEquals(Sheet.Phase.Done, m.state.value.sheet!!.phase)
    }

    @Test
    fun anOlderBackupRestoresTheVersionsOfItsRun() = runBlocking {
        val (m, engine) = loaded()
        m.choose(1)
        m.open(Scope.Apps)
        m.restore()
        assertEquals(listOf(1L, 2L), engine.posts.single().second.ids())
    }

    @Test
    fun onlyTheChosenPartsGoBack() = runBlocking {
        val (m, engine) = loaded()
        m.choose(1)
        m.open(Scope.Apps)
        m.togglePart(Part.Data)
        m.restore()
        assertEquals(listOf(1L), engine.posts.single().second.ids())
    }

    @Test
    fun aSelectionRestoresOnlyItsApps() = runBlocking {
        val (m, engine) = loaded()
        m.open(Scope.Picked, setOf("b"))
        m.restore()
        assertEquals(listOf(6L), engine.posts.single().second.ids())
    }

    @Test
    fun protectedDataIsPickedWhereRootIsThere() = runBlocking {
        val m = RestoreModel(EngineApi(Engine()), PhoneStore(MemoryValues()), here)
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
        assertEquals(listOf(3L, 6L), engine.posts.single().second.ids())
    }

    /** Installs that Android still asks about for [asks] looks, of which [cancelled] come to nothing. */
    private class Installs(var asks: Int, val cancelled: Set<String> = emptySet()) : AppInstalls {
        var onLook = {}

        override suspend fun waiting(packages: Set<String>): Boolean {
            onLook()
            return asks-- > 0
        }

        override fun failed(packages: Set<String>) = cancelled intersect packages
    }

    private suspend fun restoredWithoutRoot(installs: Installs, look: (RestoreModel) -> Unit = {}): RestoreModel {
        val m = RestoreModel(EngineApi(Engine().apply { root = false }), PhoneStore(MemoryValues()), here, installs)
        m.refresh()
        m.open(Scope.Apps)
        installs.onLook = { look(m) }
        m.restore(notInstalled = "Failed")
        return m
    }

    @Test
    fun appsAreBackOnceEveryInstallIsAnswered() = runBlocking {
        val seen = mutableListOf<Sheet.Phase?>()
        val m = restoredWithoutRoot(Installs(asks = 1)) { seen += it.state.value.sheet?.phase }
        assertEquals(listOf<Sheet.Phase?>(Sheet.Phase.Running, Sheet.Phase.Running), seen)
        assertEquals(Sheet.Phase.Done, m.state.value.sheet!!.phase)
    }

    @Test
    fun anInstallThatWasCancelledIsNotBack() = runBlocking {
        val sheet = restoredWithoutRoot(Installs(asks = 0, cancelled = setOf("b"))).state.value.sheet!!
        assertEquals(Sheet.Phase.Error, sheet.phase)
        assertEquals("Beta: Failed", sheet.problem)
    }

    @Test
    fun closingTheWindowEndsTheWaitForAnInstall() = runBlocking {
        val m = restoredWithoutRoot(Installs(asks = Int.MAX_VALUE, cancelled = setOf("b"))) {
            it.close()
            it.open(Scope.Folders)
        }
        assertEquals(Sheet.Phase.Choose, m.state.value.sheet!!.phase)
    }

    @Test
    fun anAppThatDoesNotComeBackIsTold() = runBlocking {
        val (m, _) = loaded(Engine().apply { appErrors = listOf("Alpha: no room") })
        m.open(Scope.Apps)
        m.restore()
        assertEquals("Alpha: no room", m.state.value.sheet!!.problem)
    }

    @Test
    fun theBackupNamesTheReleaseOfAnApp() = runBlocking {
        val (m, _) = loaded()
        assertEquals(listOf("2.0", "1.0"), m.state.value.runs.map { it.versionOf("a") })
    }

    @Test
    fun anAppThatIsNoLongerOnThePhoneCountsAsMissingAndKeepsItsName() = runBlocking {
        val (m, engine) = loaded(Engine().apply { gone = """{"id":8,"package":"d","part":"apk","at":2000005,"bytes":5,"label":"Delta","versionName":"4.2","versionCode":4},""" })
        assertEquals(listOf("d"), m.state.value.missing)
        assertEquals("Delta", m.state.value.labels.getValue("d").label)
        m.open(Scope.Picked, m.state.value.missing.toSet())
        m.restore()
        assertEquals(listOf(8L), engine.posts.single().second.ids())
    }

    @Test
    fun anAppThatDoesNotRunHereIsNamedAndStaysBehind() = runBlocking {
        val (m, engine) = loaded(
            Engine().apply {
                gone = """{"id":8,"package":"d","part":"apk","at":2000005,"bytes":5,"label":"Delta","minSdk":36},
                    {"id":7,"package":"d","part":"data","at":2000005,"bytes":5,"label":"Delta"},"""
            },
        )
        m.open(Scope.Picked, setOf("d"))
        assertEquals(setOf("d"), m.state.value.sheet!!.unfit)
        assertFalse(m.state.value.sheet!!.ready)

        m.close()
        m.open(Scope.Picked, setOf("b", "d"))
        assertTrue(m.state.value.sheet!!.ready)
        m.restore()
        assertEquals(listOf(6L), engine.posts.single().second.ids())
    }

    @Test
    fun theDataOfAnUnfitReleaseStillGoesIntoTheAppThatIsThere() = runBlocking {
        val (m, engine) = loaded(
            Engine().apply {
                gone = """{"id":8,"package":"c","part":"apk","at":2000005,"bytes":5,"abis":["x86_64"]},
                    {"id":7,"package":"c","part":"data","at":2000005,"bytes":5},"""
            },
        )
        m.open(Scope.Picked, setOf("c"))
        m.restore()
        assertEquals(listOf(7L), engine.posts.single().second.ids())
    }

    @Test
    fun anUnfitAppStillGoesIntoAFolder() = runBlocking {
        val (m, engine) = loaded(Engine().apply { gone = """{"id":8,"package":"d","part":"apk","at":2000005,"bytes":5,"minSdk":36},""" })
        m.open(Scope.Picked, setOf("d"))
        m.target("Download/Alt")
        assertTrue(m.state.value.sheet!!.ready)
        m.restore()
        assertEquals(listOf(8L), engine.posts.single().second.ids())
    }

    @Test
    fun aMissingAppWithoutItsInstallerIsNotOffered() = runBlocking {
        val (m, _) = loaded(Engine().apply { gone = """{"id":8,"package":"d","part":"data","at":2000005,"bytes":5,"label":"Delta"},""" })
        assertEquals(emptyList<String>(), m.state.value.missing)
    }

    @Test
    fun aBackupWithANewerReleaseThanThePhoneIsFound() = runBlocking {
        val (m, _) = loaded()
        assertEquals(listOf("b"), m.state.value.newer)
        m.choose(1)
        assertEquals(emptyList<String>(), m.state.value.newer)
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
    fun appsGoIntoTheChosenFolderWithoutTheirDeviceIds() = runBlocking {
        val (m, engine) = loaded()
        m.open(Scope.Apps)
        m.target("Download/Alt")
        m.restore()
        val body = engine.posts.single().second
        assertEquals("Download/Alt", body.getString("target"))
        assertFalse(body.getBoolean("ssaid"))
        assertEquals(listOf(3L, 4L, 5L, 6L), body.ids())
    }

    @Test
    fun aFolderThatDoesNotComeBackIsTold() = runBlocking {
        val (m, _) = loaded(Engine().apply { folderFails = true })
        m.open(Scope.Picked, setOf("s1"))
        m.restore()
        assertEquals(Sheet.Phase.Error, m.state.value.sheet!!.phase)
        assertEquals("DCIM: no room", m.state.value.sheet!!.problem)
    }

    @Test
    fun everythingBringsBackTheAppsLastSinceTheirDeviceIdsRestartThePhone() = runBlocking {
        val (m, engine) = loaded()
        m.open(Scope.All)
        assertEquals(7, m.state.value.sheet!!.count)
        m.restore()
        assertEquals(
            listOf("/api/files/sets/s2/restore", "/api/files/sets/s1/restore", "/api/android/wifi/restore", "/api/android/apps/restore", "/api/android/apps/restore"),
            engine.posts.map { it.first },
        )
        assertEquals(listOf(10L, 12L), engine.posts[3].second.ids())
        assertEquals(Sheet.Phase.Done, m.state.value.sheet!!.phase)
    }

    @Test
    fun recordsComeBackOneByOne() = runBlocking {
        val (m, engine) = loaded()
        m.open(Scope.Picked, setOf("sms"))
        assertTrue(m.state.value.sheet!!.ready)
        m.restore()
        assertEquals(listOf(12L), engine.posts.single().second.ids())
        assertTrue(loaded(Engine().apply { records = false }).first.state.value.records.isEmpty())
    }

    @Test
    fun refusedMessagesAreLeftOutAndCanBeTriedAgainAlone() = runBlocking {
        val (m, engine) = loaded(Engine().apply { root = false })
        m.open(Scope.All)
        m.restore(refused = mapOf(PhoneRecord.Messages to "SMS: no"))
        assertEquals(listOf(10L), engine.posts.first { "restore" in it.first && it.second.has("versions") }.second.ids())
        assertEquals(Sheet.Phase.Partly, m.state.value.sheet!!.phase)

        engine.posts.clear()
        m.restore()
        assertEquals(listOf(12L), engine.posts.single().second.ids())
        assertEquals(Sheet.Phase.Done, m.state.value.sheet!!.phase)
    }

    @Test
    fun otherRefusedRecordsAreToldLikeAFailure() = runBlocking {
        val (m, engine) = loaded(Engine().apply { root = false })
        m.open(Scope.Picked, setOf("sms", "calls"))
        m.restore(refused = mapOf(PhoneRecord.Messages to "SMS: no", PhoneRecord.Calls to "Calls: no"))
        assertTrue(engine.posts.isEmpty())
        assertEquals(Sheet.Phase.Error, m.state.value.sheet!!.phase)
        assertEquals("SMS: no\nCalls: no", m.state.value.sheet!!.problem)
    }

    @Test
    fun theResultIsKeptBeforeTheSmsAppIsHandedBack() = runBlocking {
        val store = PhoneStore(MemoryValues())
        val engine = Engine().apply { root = false }
        val m = RestoreModel(EngineApi(engine), store, here).also { it.refresh() }
        m.open(Scope.Picked, setOf("sms"))
        // Android ends the process when the role goes.
        var restarted: Sheet? = null
        m.restore { restarted = RestoreModel(EngineApi(engine), store, here).state.value.sheet }
        assertEquals(Sheet.Phase.Done, restarted!!.phase)
        assertTrue(restarted!!.smsBack)
        assertTrue(m.state.value.sheet!!.smsBack)
        m.close()
        assertNull(RestoreModel(EngineApi(engine), store, here).state.value.sheet)
    }

    @Test
    fun whatFailsKeepsNothingElseFromComingBackAndIsToldAtTheEnd() = runBlocking {
        val (m, engine) = loaded(Engine().apply { folderFails = true })
        m.open(Scope.All)
        m.restore()
        assertEquals(5, engine.posts.size)
        assertEquals("Arbeit: no room\nDCIM: no room", m.state.value.sheet!!.problem)
    }

    @Test
    fun everyAppThatFailedIsTold() = runBlocking {
        val (m, _) = loaded(Engine().apply { appErrors = listOf("Alpha: no room", "Beta: no root") })
        m.open(Scope.Apps)
        m.restore()
        assertEquals("Alpha: no room\nBeta: no root", m.state.value.sheet!!.problem)
    }

    @Test
    fun aFailureShowsAgainAfterARestartUntilItIsClosed() = runBlocking {
        val store = PhoneStore(MemoryValues())
        fun model() = RestoreModel(EngineApi(Engine().apply { appErrors = listOf("Alpha: no room") }), store, here)
        val m = model()
        m.refresh()
        m.open(Scope.Apps)
        m.restore()
        val restarted = model()
        assertEquals(Sheet.Phase.Error, restarted.state.value.sheet!!.phase)
        assertEquals("Alpha: no room", restarted.state.value.sheet!!.problem)
        assertFalse(restarted.state.value.sheet!!.ready)
        restarted.close()
        assertNull(model().state.value.sheet)
    }

    @Test
    fun aFailureShowsAlsoWhenTheWindowWasClosedMeanwhile() = runBlocking {
        val engine = Engine().apply { appErrors = listOf("Alpha: no room") }
        val (m, _) = loaded(engine)
        m.open(Scope.Apps)
        engine.onPost = m::close
        m.restore()
        assertEquals("Alpha: no room", m.state.value.sheet!!.problem)
    }

    @Test
    fun anAppCountsItsOwnBackupsOnly() = runBlocking {
        val (m, _) = loaded()
        assertEquals(listOf(0, 1), m.state.value.backupsOf("a"))
        assertEquals(listOf(0), m.state.value.backupsOf("b"))
    }

    @Test
    fun aBackupIsProtectedWithEverythingItWrote() = runBlocking {
        val engine = FakeEngine(
            "GET /api/android/status" to """{"ok":true,"root":true}""",
            "GET /api/android/apps" to """{"ok":true,"apps":[]}""",
            "GET /api/android/versions" to """{"ok":true,"versions":[{"id":2,"package":"a","part":"apk","at":2000010,"bytes":5},{"id":1,"package":"a","part":"apk","at":1000000,"bytes":5}]}""",
            "GET /api/files" to """{"ok":true,"fileSets":[{"id":"s1","name":"DCIM","path":"DCIM"}]}""",
            "GET /api/files/sets/s1/snapshots" to """{"ok":true,"snapshots":[{"id":"x1","time":"1970-01-24T03:33:40Z"}]}""",
            "GET /api/android/runs" to """{"ok":true,"runs":[{"id":"run1","kind":"backup","status":"success","startedAt":2000000,"finishedAt":2000030,"note":"Old"}]}""",
        )
        val m = RestoreModel(EngineApi(engine), phoneStore(), here).also { it.refresh() }
        assertEquals("Old", m.state.value.run?.by?.note)
        m.change("Before the trip", true)
        val body = engine.bodies("PATCH /api/android/backup").single()
        assertEquals("run1", body.getString("run"))
        assertEquals("Before the trip", body.getString("note"))
        assertTrue(body.getBoolean("protected"))
        assertEquals("[2]", body.getJSONArray("versions").toString())
        assertEquals("x1", body.getJSONArray("folders").getJSONObject(0).getString("snapshot"))
    }

    @Test
    fun aBackupOfTheRecordsAloneIsOneToChooseAndProtect() = runBlocking {
        val engine = FakeEngine(
            "GET /api/android/status" to """{"ok":true,"records":true}""",
            "GET /api/android/versions" to """{"ok":true,"versions":[
                {"id":3,"package":"sms","part":"sms","at":2000010,"bytes":5},{"id":2,"package":"calls","part":"calls","at":2000005,"bytes":4},{"id":1,"package":"sms","part":"sms","at":1000000,"bytes":3}]}""",
            "GET /api/android/runs" to """{"ok":true,"runs":[{"id":"run1","kind":"backup","status":"success","startedAt":2000000,"finishedAt":2000030}]}""",
        )
        val m = RestoreModel(EngineApi(engine), phoneStore(), here).also { it.refresh() }
        assertEquals(listOf(2_000_010L, 1_000_000L), m.state.value.runs.map { it.at })
        val newest = m.state.value.runs.first()
        assertEquals("run1", newest.by?.id)
        assertEquals(emptyList<String>(), newest.packages)
        assertEquals(9L, newest.bytes)
        m.open(Scope.All)
        assertEquals(listOf(3L, 2L), m.state.value.sheet?.records?.map { it.id })
        m.close()
        m.change("", true)
        assertEquals("[3,2]", engine.bodies("PATCH /api/android/backup").single().getJSONArray("versions").toString())
    }

    @Test
    fun aNoteAloneLeavesTheProtectionAsItIs() = runBlocking {
        val engine = FakeEngine(
            "GET /api/android/versions" to """{"ok":true,"versions":[{"id":2,"package":"a","part":"apk","at":2000010,"bytes":5}]}""",
            "GET /api/android/runs" to """{"ok":true,"runs":[{"id":"run1","kind":"backup","status":"success","startedAt":2000000,"finishedAt":2000030}]}""",
        )
        val m = RestoreModel(EngineApi(engine), phoneStore(), here).also { it.refresh() }
        m.change("Before the trip", false)
        assertFalse(engine.bodies("PATCH /api/android/backup").single().has("protected"))
    }
}
