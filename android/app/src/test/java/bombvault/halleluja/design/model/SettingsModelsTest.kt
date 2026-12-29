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
import java.time.DayOfWeek

class SettingsModelsTest {
    @get:Rule
    val folder = TemporaryFolder()

    private class Engine : Transport {
        val sent = mutableListOf<Triple<String, String, JSONObject>>()
        var templates = "[]"
        var root = true

        override suspend fun send(method: String, path: String, body: String?): Reply {
            val json = JSONObject(body ?: "{}")
            sent += Triple(method, path, json)
            return when {
                path == "/api/android/templates" && method == "GET" -> Reply(200, """{"ok":true,"templates":$templates}""")
                path == "/api/repos" && method == "POST" -> Reply(200, JSONObject().put("ok", true).put("repo", JSONObject().put("id", "r9").put("name", json.getString("name")).put("repo", json.getString("repo"))).toString())
                path == "/api/settings" -> Reply(200, """{"ok":true,"settings":{"filesEnabled":false,"filesSchedule":"off","language":"de"}}""")
                path == "/api/files" -> Reply(200, """{"ok":true,"fileSets":[{"id":"s1","name":"DCIM","path":"DCIM"}]}""")
                path == "/api/android/status" -> Reply(200, """{"ok":true,"root":$root,"records":true,"storage":"/storage/emulated/0"}""")
                path == "/api/android/connect" -> Reply(200, """{"ok":true,"location":"rclone:${json.getString("name")}:${json.getString("dir")}","question":null}""")
                else -> Reply(200, """{"ok":true}""")
            }
        }
    }

    @Test
    fun theScheduleIsSavedAsATemplateWithItsConditions() = runBlocking {
        val engine = Engine()
        val store = PhoneStore(MemoryValues()).also { it.timing = Timing(minutes = 150); it.excluded = setOf("a.b"); it.onlyWifi = true; it.onlyCharging = false }
        ScheduleModel(EngineApi(engine), store).save()
        val (method, path, body) = engine.sent.first { it.second == "/api/android/templates" && it.first == "POST" }
        assertEquals("/api/android/templates", path)
        assertEquals("POST", method)
        assertEquals("daily 02:30", body.getString("cadence"))
        assertTrue(body.getJSONObject("conditions").getBoolean("unmeteredWifi"))
        assertFalse(body.getJSONObject("conditions").getBoolean("charging"))
        assertEquals("a.b", body.getJSONObject("select").getJSONArray("exclude").getString(0))
    }

    @Test
    fun theMainPlanTakesTheFoldersAndNetworksSoItsConditionsHoldForThem() = runBlocking {
        val engine = Engine()
        val store = PhoneStore(MemoryValues()).also { it.wifi = false; it.records = setOf(PhoneRecord.Contacts) }
        ScheduleModel(EngineApi(engine), store).save()
        val plan = engine.sent.first { it.first == "POST" && it.second == "/api/android/templates" }.third
        assertTrue(plan.getBoolean("folders"))
        assertFalse(plan.getBoolean("phone"))
        assertEquals("""["contacts"]""", plan.getJSONArray("records").toString())
        val settings = engine.sent.single { it.first == "PUT" && it.second == "/api/settings" }.third
        assertEquals("off", settings.getString("filesSchedule"))
        assertTrue(settings.getBoolean("filesEnabled"))
        assertEquals("de", settings.getString("language"))
    }

    @Test
    fun withoutRootAPlanTakesTheRecordsThatAndroidAllowed() = runBlocking {
        val engine = Engine().apply { root = false }
        val store = phoneStore().also { it.answered(setOf(PhoneRecord.Calls, PhoneRecord.Contacts), setOf(PhoneRecord.Calls)) }
        ScheduleModel(EngineApi(engine), store).save()
        val plan = engine.sent.first { it.first == "POST" && it.second == "/api/android/templates" }.third
        assertEquals("""["calls"]""", plan.getJSONArray("records").toString())
    }

    @Test
    fun plansFollowTheRecordsThePhoneHandsOut() = runBlocking {
        val engine = Engine().apply {
            root = false
            templates = """[{"id":"t1","name":"${ScheduleModel.NAME}","cadence":"daily 01:00","records":["sms","calls"]},
                {"id":"t2","name":"Phone","cadence":"daily 03:00","phone":true,"records":["calls"]},
                {"id":"t3","name":"Photos","cadence":"daily 03:00","folders":true}]"""
        }
        val store = phoneStore().also { it.answered(setOf(PhoneRecord.Calls), setOf(PhoneRecord.Calls)) }
        ScheduleModel(EngineApi(engine), store).followRecords()
        val (_, path, plan) = engine.sent.single { it.first == "PUT" }
        assertEquals("/api/android/templates/t1", path)
        assertEquals("""["calls"]""", plan.getJSONArray("records").toString())
        assertEquals("daily 01:00", plan.getString("cadence"))
    }

    @Test
    fun aPlanWithThePhoneReadsTheChosenAccounts() = runBlocking {
        val engine = Engine().apply {
            templates = """[{"id":"t2","name":"Phone","cadence":"daily 03:00","phone":true},{"id":"t3","name":"Photos","cadence":"daily 03:00","folders":true}]"""
        }
        val store = phoneStore().also { it.accounts = setOf(PhoneRecord.Calendar) }
        ScheduleModel(EngineApi(engine), store).save()
        val saved = engine.sent.filter { it.second.startsWith("/api/android/templates") && it.first != "GET" }.map { it.third }
        assertEquals(listOf("""["calendar"]""", """["calendar"]""", "[]"), saved.map { it.getJSONArray("accounts").toString() })
    }

    @Test
    fun aPlanKeepsItsAccountsWhenOnlyTheRecordsChange() = runBlocking {
        val engine = Engine().apply {
            templates = """[{"id":"t2","name":"Phone","cadence":"daily 03:00","phone":true,"records":["contacts"],"accounts":["contacts"]}]"""
        }
        ScheduleModel(EngineApi(engine), phoneStore().also { it.accounts = setOf(PhoneRecord.Contacts) }).followRecords()
        assertEquals("""["contacts"]""", engine.sent.single { it.first == "PUT" }.third.getJSONArray("accounts").toString())
    }

    @Test
    fun theNumberOfBackupsAndTheBatteryGoIntoEveryPlan() = runBlocking {
        val engine = Engine()
        engine.templates = """[{"id":"t2","name":"Photos","cadence":"daily 03:00","folders":true}]"""
        val store = phoneStore().also { it.keep = 7; it.minBattery = 40 }
        ScheduleModel(EngineApi(engine), store).save()
        val saved = engine.sent.filter { it.second.startsWith("/api/android/templates") && it.first != "GET" }.map { it.third }
        assertEquals(listOf(7, 7), saved.map { it.getInt("keep") })
        assertEquals(listOf(40, 40), saved.map { it.getJSONObject("conditions").getInt("minBattery") })
    }

    @Test
    fun theNumberOfBackupsAndTheBatteryMoveAlongAsNumbers() {
        val old = PhoneStore(MemoryValues()).also { it.keep = 7; it.minBattery = 40 }
        val new = PhoneStore(MemoryValues()).also { it.restore(old.snapshot()) }
        assertEquals(7 to 40, new.keep to new.minBattery)
    }

    @Test
    fun aNewPlanBacksUpTheChosenParts() = runBlocking {
        val engine = Engine()
        ScheduleModel(EngineApi(engine), phoneStore()).add("Photos", Timing(Rhythm.Every, 5, Span.Hours), setOf(PlanPart.Folders, PlanPart.Phone))
        val body = engine.sent.single { it.first == "POST" }.third
        assertEquals("hours 5", body.getString("cadence"))
        assertEquals(0, body.getJSONArray("parts").length())
        assertTrue(body.getBoolean("folders") && body.getBoolean("phone"))
        assertEquals("r1", body.getString("repo"))
    }

    @Test
    fun aCleanUpPlanNamesTheAgeOfWhatGoes() = runBlocking {
        val engine = Engine()
        ScheduleModel(EngineApi(engine), phoneStore()).addCleanup("Tidy", Timing(), olderThanDays = 90)
        val body = engine.sent.single { it.first == "POST" }.third
        assertEquals("cleanup", body.getString("task"))
        assertEquals(90, body.getInt("olderThanDays"))
        assertFalse(body.getBoolean("folders"))
    }

    @Test
    fun aSecondPlanOfTheSameNameIsCounted() = runBlocking {
        val engine = Engine().apply { templates = """[{"id":"t1","name":"Tidy","cadence":"daily 03:00"},{"id":"t2","name":"Tidy 2","cadence":"daily 04:00"}]""" }
        val model = ScheduleModel(EngineApi(engine), phoneStore())
        model.add("Tidy", Timing())
        model.addCleanup("Tidy", Timing())
        model.add("Photos", Timing())
        assertEquals(listOf("Tidy 3", "Tidy 3", "Photos"), engine.sent.filter { it.first == "POST" }.map { it.third.getString("name") })
    }

    private fun withPhotos() = Engine().apply {
        templates = """[{"id":"t1","name":"${ScheduleModel.NAME}","cadence":"daily 01:00"},{"id":"t2","name":"Tidy","cadence":"daily 03:00"},
            {"id":"t3","name":"Photos","cadence":"30 4 1 * *","folders":true,"keep":5,"conditions":{"charging":true,"minBattery":40}}]"""
    }

    @Test
    fun aChangedPlanTakesWhatThePersonChose() = runBlocking {
        val engine = withPhotos()
        ScheduleModel(EngineApi(engine), phoneStore()).change("t3", "Tidy", Timing(minutes = 300), setOf(PlanPart.Apps, PlanPart.Phone))
        val (method, path, body) = engine.sent.last()
        assertEquals("PUT" to "/api/android/templates/t3", method to path)
        assertEquals("Tidy 2", body.getString("name"))
        assertEquals("daily 05:00", body.getString("cadence"))
        assertTrue(body.getJSONArray("parts").length() > 0 && body.getJSONArray("records").length() > 0)
        assertTrue(body.getBoolean("phone"))
        assertFalse(body.getBoolean("folders"))
        assertEquals(5, body.getInt("keep"))
        assertEquals(40, body.getJSONObject("conditions").getInt("minBattery"))
    }

    @Test
    fun aPlanKeepsItsNameAndATimingTheAppCannotRead() = runBlocking {
        val engine = withPhotos()
        ScheduleModel(EngineApi(engine), phoneStore()).change("t3", "Photos", timing = null, parts = emptySet(), olderThanDays = 90)
        val body = engine.sent.last().third
        assertEquals("Photos", body.getString("name"))
        assertEquals("30 4 1 * *", body.getString("cadence"))
        assertEquals("cleanup", body.getString("task"))
        assertEquals(90, body.getInt("olderThanDays"))
        assertFalse(body.getBoolean("folders"))
    }

    @Test
    fun aPlanOffersItsOwnRhythmBesideTheUsualOnes() {
        val usual = rhythmsFor(null)
        assertEquals(3, usual.size)
        assertEquals(usual, rhythmsFor(Timing(Rhythm.Every, 2, Span.Days, minutes = 300)))
        val own = Timing(Rhythm.Every, 5, Span.Hours)
        assertEquals(usual + own, rhythmsFor(own))
    }

    @Test
    fun aPlanSaysWhatItDoesAndWhenItRunsNext() = runBlocking {
        val engine = Engine().apply {
            templates = """[{"id":"t1","name":"${ScheduleModel.NAME}","cadence":"hours 6","nextRunAt":500},
                {"id":"t2","name":"Photos","cadence":"hours 5","parts":[],"folders":true,"phone":true,"nextRunAt":900},
                {"id":"t3","name":"Tidy","cadence":"daily 03:00","task":"cleanup","olderThanDays":30}]"""
        }
        val model = ScheduleModel(EngineApi(engine), phoneStore())
        val (photos, tidy) = model.plans()
        assertEquals(setOf(PlanPart.Folders, PlanPart.Phone), photos.parts)
        assertEquals(900, photos.nextRun)
        assertTrue(tidy.cleanup)
        assertEquals(30, tidy.olderThanDays)
        assertEquals(500L, model.nextRun())
    }

    @Test
    fun theNextRunIsTheSoonestOfAllPlans() {
        fun plan(at: Long) = Plan("p$at", "Photos", null, 0, nextRun = at)
        assertEquals(400L, soonest(500, listOf(plan(900), plan(400))))
        assertEquals(500L, soonest(500, listOf(plan(0))))
        assertEquals(900L, soonest(null, listOf(plan(900))))
        assertEquals(null, soonest(null, listOf(plan(0))))
    }

    @Test
    fun savingTheMainPlanCarriesItsPlaceAndChoicesIntoTheOthers() = runBlocking {
        val engine = Engine().apply {
            templates = """[{"id":"t1","name":"${ScheduleModel.NAME}","cadence":"daily 01:00"},{"id":"t2","name":"All","builtin":true,"cadence":""},
                {"id":"t3","name":"Games","cadence":"30 4 1 * *","parts":["apk"]}]"""
        }
        ScheduleModel(EngineApi(engine), phoneStore().also { it.excluded = setOf("a.b"); it.withoutPermissions = setOf("c.d") }).save()
        val body = engine.sent.single { it.second == "/api/android/templates/t3" }.third
        assertEquals("30 4 1 * *", body.getString("cadence"))
        assertEquals("r1", body.getString("repo"))
        assertEquals("a.b", body.getJSONObject("select").getJSONArray("exclude").getString(0))
        assertEquals("""["c.d"]""", body.getJSONArray("withoutPermissions").toString())
    }

    @Test
    fun anotherPlaceTakesThePlansAndTheFoldersAlong() = runBlocking {
        val root = folder.newFolder("storage")
        val engine = Engine()
        StorageModel(EngineApi(engine), phoneStore()).chooseFolder(Volume("handy", root), emptyList(), label = "Handy")
        assertEquals("r9", engine.sent.single { it.first == "PATCH" && it.second == "/api/files/sets/s1" }.third.getString("repo"))
        assertEquals("r9", engine.sent.first { it.first == "POST" && it.second == "/api/android/templates" }.third.getString("repo"))
    }

    @Test
    fun ownPlansAreTheTemplatesBesideTheMainOne() = runBlocking {
        val engine = Engine().apply {
            templates = """[{"id":"t1","name":"${ScheduleModel.NAME}","cadence":"daily 01:00"},{"id":"t2","name":"All","builtin":true,"cadence":""},
                {"id":"t3","name":"Games","cadence":"everyN 2 03:00","lastRunAt":40,"parts":["apk"]}]"""
        }
        val model = ScheduleModel(EngineApi(engine), PhoneStore(MemoryValues()))
        assertEquals(listOf(Plan("t3", "Games", Timing(Rhythm.Every, 2, Span.Days, minutes = 180), 40, setOf(PlanPart.Apps))), model.plans())
        model.delete("t3")
        assertEquals("DELETE" to "/api/android/templates/t3", engine.sent.last().let { it.first to it.second })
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
        StorageModel(EngineApi(engine), store).chooseFolder(Volume("handy", root), listOf("Sicherungen"), label = "Handy-Speicher/Sicherungen")
        val body = engine.sent.single { it.second == "/api/repos" }.third
        assertEquals(java.io.File(root, "Sicherungen").path.replace('\\', '/'), body.getString("repo").replace('\\', '/'))
        assertEquals(Storage("local", "Handy-Speicher/Sicherungen", "r9", java.io.File(root, "Sicherungen").path), store.storage)
    }

    @Test
    fun theFolderPickerListsVisibleFoldersOnly() {
        val root = folder.newFolder("storage")
        java.io.File(root, "DCIM").mkdirs()
        java.io.File(root, ".hidden").mkdirs()
        java.io.File(root, "file.txt").writeText("x")
        assertEquals(listOf("DCIM"), FolderPicker(Volume("handy", root)).children())
    }

    @Test
    fun theFolderPickerWalksIntoAFolderAndBack() {
        val root = folder.newFolder("storage")
        java.io.File(root, "A/B").mkdirs()
        val picker = FolderPicker(Volume("handy", root))
        picker.enter("A")
        assertEquals(listOf("B"), picker.children())
        picker.up()
        assertEquals(emptyList<String>(), picker.path)
    }

    @Test
    fun aNewFolderIsMadeBelowThePath() {
        val root = folder.newFolder("storage")
        val picker = FolderPicker(Volume("handy", root))
        assertEquals(null, picker.create(" Neu "))
        assertEquals(listOf("Neu"), picker.path)
        picker.up()
        assertEquals(listOf("Neu"), picker.children())
    }

    @Test
    fun aFolderNameThatDoesNotWorkSaysWhy() {
        val root = folder.newFolder("storage")
        java.io.File(root, "Urlaub").mkdirs()
        val picker = FolderPicker(Volume("handy", root))
        assertEquals(NameFault.Characters, picker.create("a/b"))
        assertEquals(NameFault.Characters, picker.create(".."))
        assertEquals(NameFault.Taken, picker.create("urlaub"))
        assertEquals(emptyList<String>(), picker.path)
    }

    @Test
    fun aNetworkShareIsStoredAsARemoteAndThenAsARepository() = runBlocking {
        val engine = Engine()
        val store = PhoneStore(MemoryValues())
        val model = StorageModel(EngineApi(engine), store)
        model.saveFolder("smb", "NAS", model.addRemote("smb", "NAS", mapOf("host" to "nas", "share" to "share", "user" to "anna"), "secret"), "BombVault")
        val remote = engine.sent.single { it.second == "/api/android/connect" }.third
        assertEquals("smb", remote.getString("provider"))
        assertEquals(mapOf("host" to "nas", "pass" to "secret", "user" to "anna"), remote.getJSONObject("settings").texts())
        assertEquals("rclone:NAS:share/BombVault", engine.sent.single { it.second == "/api/repos" }.third.getString("repo"))
        assertEquals("smb", store.storage!!.kind)
    }
}

private fun JSONObject.texts() = keys().asSequence().associateWith { getString(it) }

class RemoteFieldsTest {
    private val engine = FakeEngine("POST /api/android/connect" to """{"ok":true,"location":"rclone:x:/"}""", "POST /api/repos" to """{"ok":true,"repo":{"id":"r1"}}""")
    private val model = StorageModel(EngineApi(engine), PhoneStore(MemoryValues()), backsUp = false)

    private fun sent() = engine.bodies("POST /api/android/connect").single()

    @Test
    fun aBucketGoesOutUnderTheNamesItsServiceUses() = runBlocking {
        model.addRemote("s3", "s3-x", mapOf("url" to "s3.example.org", "share" to "photos", "user" to "id"), "key")
        assertEquals("photos", sent().getString("dir"))
        assertEquals(mapOf("endpoint" to "s3.example.org", "access_key_id" to "id", "secret_access_key" to "key"), sent().getJSONObject("settings").texts())
    }

    @Test
    fun aNewPasswordGoesToTheShareThatIsThere() = runBlocking {
        model.renewRemote(Storage("s3", "Bucket/BombVault", "r7"), emptyMap(), "new")
        assertEquals("r7", sent().getString("repo"))
        assertEquals("s3", sent().getString("provider"))
        assertEquals(mapOf("secret_access_key" to "new"), sent().getJSONObject("settings").texts())
        assertTrue(engine.bodies("POST /api/repos").isEmpty())
    }

    @Test
    fun aNewLoginOfAServerGoesToThePlaceThatIsThere() = runBlocking {
        val engine = FakeEngine("POST /api/android/storage/login" to """{"ok":true}""")
        val place = Storage("bombvault", "attic/BombVault", "r7")
        val store = PhoneStore(MemoryValues()).also { it.storage = place }

        StorageModel(EngineApi(engine), store).renewReceiver(place, "rest:http://pixel:new@nas:8000/pixel")

        val sent = engine.bodies("POST /api/android/storage/login").single()
        assertEquals(mapOf("repo" to "r7", "location" to "rest:http://pixel:new@nas:8000/pixel"), sent.texts())
        assertEquals(1, engine.sent.size)
        assertEquals(place, store.storage)
    }

    @Test
    fun theStartFolderOfAServerHoldsTheBackups() = runBlocking {
        val at = model.addRemote("sftp", "x", mapOf("host" to "nas", "user" to "anna", "dir" to "/"), "pw")
        assertEquals("/", sent().getString("dir"))
        model.saveFolder("sftp", "x", at, "BombVault/Handy")
        assertEquals("rclone:x:/BombVault/Handy", engine.bodies("POST /api/repos").single().getString("repo"))
    }
}

class PhoneStoreFileTest {
    @Test
    fun theChoicesComeBackAndThePlaceOfTheBackupsStaysBehind() {
        val from = PhoneStore(MemoryValues()).also {
            it.theme = Theme.Dark
            it.timing = Timing(Rhythm.Weekdays, 3, Span.Weeks, setOf(DayOfWeek.MONDAY, DayOfWeek.SUNDAY), 150)
            it.lockAfter = LockAfter(LockAfter.CUSTOM, 3, true)
            it.onlyWifi = false
            it.keyWritten = true
            it.excluded = setOf("a.b")
            it.withoutPermissions = setOf("c.d")
            it.wifi = false
            it.records = setOf(PhoneRecord.Messages)
            it.accounts = setOf(PhoneRecord.Contacts)
            it.storage = Storage("local", "x", "r1")
            it.templateId = "t1"
        }
        val to = PhoneStore(MemoryValues())
        to.restore(from.snapshot())
        assertEquals(Theme.Dark, to.theme)
        assertEquals(from.timing, to.timing)
        assertEquals(from.lockAfter, to.lockAfter)
        assertFalse(to.onlyWifi)
        assertTrue(to.keyWritten)
        assertEquals(setOf("a.b"), to.excluded)
        assertEquals(setOf("c.d"), to.withoutPermissions)
        assertFalse(to.wifi)
        assertEquals(setOf(PhoneRecord.Messages), to.records)
        assertEquals(setOf(PhoneRecord.Contacts), to.accounts)
        assertEquals(null, to.storage)
        assertEquals("", to.templateId)
    }

    @Test
    fun whatAndroidAllowedStaysBehind() {
        val from = PhoneStore(MemoryValues()).also { it.answered(PhoneRecord.entries.toSet(), setOf(PhoneRecord.Calls)) }
        val to = PhoneStore(MemoryValues()).also { it.restore(from.snapshot()) }
        assertEquals(emptySet<PhoneRecord>(), to.allowed + to.refused)
    }

    @Test
    fun aKeyOfAnotherKindIsIgnored() {
        val to = PhoneStore(MemoryValues())
        to.restore(mapOf("welcomed" to "true", "sched.min" to "not a number", "theme" to "Light"))
        assertFalse(to.welcomed)
        assertEquals(Timing(), to.timing)
        assertEquals(Theme.Light, to.theme)
    }
}
