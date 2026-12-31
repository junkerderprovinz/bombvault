package bombvault.halleluja.design.model

import bombvault.halleluja.design.engine.EngineApi
import kotlinx.coroutines.runBlocking
import org.json.JSONArray
import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder
import java.io.File

class RemotePlanTest {
    @get:Rule
    val folder = TemporaryFolder()

    private val engine = FakeEngine(
        "GET /api/android/status" to """{"ok":true,"root":false,"records":true}""",
        "GET /api/android/apps" to """{"ok":true,"apps":[
            {"package":"org.example.mail","label":"Mail"},{"package":"org.example.game","label":"Game"},{"package":"android","label":"Android","system":true}]}""",
        "GET /api/files" to """{"ok":true,"fileSets":[{"id":"s1","name":"DCIM","path":"DCIM"}]}""",
        "GET /api/settings" to """{"ok":true,"settings":{}}""",
        "POST /api/files/sets" to """{"ok":true,"id":"n1"}""",
        "GET /api/android/templates" to """{"ok":true,"templates":[
            {"id":"m","name":"${ScheduleModel.NAME}","cadence":"daily 02:00","parts":["apk"]},
            {"id":"p","name":"Photos","cadence":"daily 20:00","folders":true},
            {"id":"c","name":"Tidy","cadence":"daily 21:00","task":"cleanup"},
            {"id":"o","name":"Odd","cadence":"5 4 1 * *","folders":true}]}""",
    )
    private val store = phoneStore().also { it.answered(setOf(PhoneRecord.Contacts), setOf(PhoneRecord.Contacts)) }
    private var files = true
    private val plan by lazy { RemotePlan(EngineApi(engine), store, "Pixel", folder.root) { files } }

    @Before
    fun folders() {
        listOf("DCIM/Camera", "Music", ".hidden", "Documents/Work/Deep").forEach { File(folder.root, it).mkdirs() }
    }

    private fun report() = runBlocking { plan.report() }

    /** The change a server would send after a person edited what the phone last reported. */
    private fun change(edit: JSONObject.() -> Unit): JSONObject {
        val seen = report()
        return JSONObject().put("id", "w1").put("state", seen.getString("state")).put("settings", JSONObject(seen.getJSONObject("settings").toString()).apply(edit))
    }

    private fun take(wanted: JSONObject, agreed: () -> Boolean = { true }) = runBlocking { plan.take(wanted, agreed) }

    private fun JSONArray.words() = (0 until length()).map { getString(it) }

    private fun writes() = engine.sent.filterNot { it.first.startsWith("GET ") }

    private fun assertRefused(why: Refusal, wanted: JSONObject, agreed: () -> Boolean = { true }) {
        val before = report().toString()
        engine.sent.clear()
        assertEquals(Took(why), take(wanted, agreed))
        assertEquals(emptyList<Pair<String, JSONObject>>(), writes())
        assertEquals(before, report().toString())
    }

    @Test
    fun theReportSaysWhatThePhoneBacksUpAndWhatThereIsToChoose() {
        store.excluded = setOf("org.example.game")
        store.minBattery = 30
        val report = report()
        val settings = report.getJSONObject("settings")
        assertTrue(settings.getBoolean("on"))
        assertEquals("daily 02:00", settings.getString("cadence"))
        assertEquals(30, settings.getInt("minBattery"))
        assertEquals(listOf("org.example.game"), settings.getJSONArray("excluded").words())
        assertEquals(listOf("DCIM"), settings.getJSONArray("folders").words())
        assertEquals(listOf("contacts"), settings.getJSONArray("records").words())
        val choices = report.getJSONObject("choices")
        assertEquals(listOf("org.example.mail", "org.example.game"), (0..1).map { choices.getJSONArray("apps").getJSONObject(it).getString("package") })
        assertEquals(2, choices.getJSONArray("apps").length())
        assertEquals(listOf("DCIM", "DCIM/Camera", "Documents", "Documents/Work", "Music"), choices.getJSONArray("folders").words())
        assertEquals(listOf("sms", "calls", "contacts", "calendar"), choices.getJSONArray("records").words())
        assertEquals(listOf("contacts", "calendar"), choices.getJSONArray("accounts").words())
        assertFalse(choices.getBoolean("wifi"))
    }

    @Test
    fun onlyPlansThatBackUpAndHaveAKnownRhythmCanBeMoved() {
        val plans = report().getJSONObject("settings").getJSONArray("plans")
        assertEquals(listOf("p"), (0 until plans.length()).map { plans.getJSONObject(it).getString("id") })
    }

    @Test
    fun theReportNamesNothingSecret() {
        store.storage = Storage("sftp", "Attic", "rclone:secret-place")
        store.keep = 7
        store.withoutPermissions = setOf("org.example.mail")
        val text = report().toString()
        listOf("secret-place", "Attic", "keep", "withoutPermissions").forEach { assertFalse(it, it in text) }
    }

    @Test
    fun aChangeOfTheScheduleReachesTheEngine() {
        val took = take(
            change {
                put("cadence", "weekly Mon,Fri 04:30")
                put("onlyCharging", false)
                put("minBattery", 40)
            },
        )
        assertEquals(Took(schedule = true), took)
        assertEquals("weekly Mon,Fri 04:30", store.timing.cadence)
        val saved = engine.bodies("PUT /api/android/templates/m").single()
        assertEquals("weekly Mon,Fri 04:30", saved.getString("cadence"))
        assertFalse(saved.getJSONObject("conditions").getBoolean("charging"))
        assertEquals(40, saved.getJSONObject("conditions").getInt("minBattery"))
    }

    @Test
    fun aPlanOfItsOwnRunsAtTheNewTimeAndKeepsWhatItHolds() {
        take(change { put("plans", JSONArray("""[{"id":"p","cadence":"everyN 3 06:00"}]""")) })
        val saved = engine.bodies("PUT /api/android/templates/p").last()
        assertEquals("everyN 3 06:00", saved.getString("cadence"))
        assertEquals("Photos", saved.getString("name"))
        assertTrue(saved.getBoolean("folders"))
    }

    @Test
    fun aChangeOfTheSelectionTakesAppsFoldersAndRecords() {
        val took = take(
            change {
                put("excluded", JSONArray(listOf("org.example.mail")))
                put("folders", JSONArray(listOf("Music")))
                put("records", JSONArray())
            },
        )
        assertEquals(Took(selection = true), took)
        assertEquals(setOf("org.example.mail"), store.excluded)
        assertEquals("Music", engine.bodies("POST /api/files/sets").single().getString("path"))
        assertEquals(1, engine.bodies("DELETE /api/files/sets/s1").size)
        assertFalse(PhoneRecord.Contacts in store.records)
    }

    @Test
    fun whatAChangeLeavesOutStaysAsItIs() {
        store.excluded = setOf("org.example.game")
        val seen = report()
        take(JSONObject().put("id", "w1").put("state", seen.getString("state")).put("settings", JSONObject("""{"onlyWifi":false}""")))
        assertFalse(store.onlyWifi)
        assertEquals(setOf("org.example.game"), store.excluded)
        assertTrue(engine.bodies("DELETE /api/files/sets/s1").isEmpty())
    }

    @Test
    fun aChangeThatNamesAnythingElseIsRefusedAsAWhole() {
        val foreign = mapOf<String, Any>(
            "keep" to 1, "password" to "x", "key" to "x", "repo" to "elsewhere", "storage" to JSONObject("""{"repo":"x"}"""), "withoutPermissions" to JSONArray(listOf("org.example.mail")),
            "delete" to true, "cleanup" to JSONArray(), "restore" to JSONArray(listOf("org.example.mail")), "root" to true, "shizuku" to true, "retention" to 1, "ON" to false,
        )
        for ((name, value) in foreign) {
            assertRefused(
                Refusal.Fields,
                change {
                    put("on", false)
                    put(name, value)
                },
            )
        }
        assertRefused(Refusal.Fields, change { put("plans", JSONArray("""[{"id":"p","cadence":"daily 03:00","keep":1}]""")) })
        assertTrue(store.scheduleOn)
    }

    @Test
    fun aValueThatDoesNotFitIsRefusedAsAWhole() {
        val bad = listOf<JSONObject.() -> Unit>(
            { put("on", "yes") },
            { put("cadence", "* * * * *") },
            { put("cadence", "daily 25:00") },
            { put("cadence", "daily -1:00") },
            { put("cadence", "everyN 0 02:00") },
            { put("cadence", "everyN 4000 02:00") },
            { put("cadence", "hours 0") },
            { put("cadence", "*/15 */6 * * *; rm") },
            { put("cadence", 5) },
            { put("minBattery", 101) },
            { put("minBattery", -1) },
            { put("minBattery", "30") },
            { put("excluded", "org.example.mail") },
            { put("excluded", JSONArray("[1]")) },
            { put("excluded", JSONObject.NULL) },
            { put("records", JSONArray(listOf("passwords"))) },
            { put("accounts", JSONArray(listOf("sms"))) },
            { put("folders", JSONArray(listOf("../../data"))) },
            { put("folders", JSONArray(listOf("DCIM/../../x"))) },
            { put("folders", JSONArray(listOf("/etc"))) },
            { put("folders", JSONArray(listOf(""))) },
            { put("folders", JSONArray(listOf(".hidden"))) },
            { put("folders", JSONArray(listOf("Music\n"))) },
            { put("plans", JSONArray("""[{"id":"p"}]""")) },
            { put("plans", JSONArray("""["p"]""")) },
        )
        for (edit in bad) assertRefused(Refusal.Values, change(edit))
    }

    @Test
    fun whatThePhoneDoesNotHaveIsRefusedAsAWhole() {
        val gone = listOf<JSONObject.() -> Unit>(
            { put("excluded", JSONArray(listOf("org.example.gone"))) },
            { put("folders", JSONArray(listOf("DCIM", "Nowhere"))) },
            { put("plans", JSONArray("""[{"id":"c","cadence":"daily 03:00"}]""")) },
            { put("plans", JSONArray("""[{"id":"o","cadence":"daily 03:00"}]""")) },
            { put("wifi", true) },
        )
        for (edit in gone) assertRefused(Refusal.Missing, change(edit))
    }

    @Test
    fun anAppThatIsGoneStaysLeftOutWithoutBeingRefused() {
        store.excluded = setOf("org.example.gone")
        assertEquals(Took(selection = true), take(change { put("excluded", JSONArray(listOf("org.example.gone", "org.example.mail"))) }))
    }

    @Test
    fun aChangeMadeOnThePhoneSinceWins() {
        val wanted = change { put("cadence", "daily 05:00") }
        store.excluded = setOf("org.example.mail")
        assertRefused(Refusal.Changed, wanted)
        assertEquals("daily 02:00", store.timing.cadence)
    }

    @Test
    fun aFolderAddedOnThePhoneSinceWins() {
        val wanted = change { put("cadence", "daily 05:00") }
        engine.answer("GET /api/files", """{"ok":true,"fileSets":[{"id":"s1","name":"DCIM","path":"DCIM"},{"id":"s2","name":"Music","path":"Music"}]}""")
        assertRefused(Refusal.Changed, wanted)
    }

    @Test
    fun nothingIsChangedOnceThePersonTookTheirConsentBack() {
        val wanted = change { put("cadence", "daily 05:00") }
        engine.sent.clear()
        assertEquals(null, take(wanted) { false })
        assertEquals(emptyList<Pair<String, JSONObject>>(), writes())
        assertEquals("daily 02:00", store.timing.cadence)
    }

    @Test
    fun aRecordAndroidHasNotAllowedWaitsForThePerson() {
        take(change { put("records", JSONArray(listOf("contacts", "sms"))) })
        assertEquals(setOf(PhoneRecord.Messages), store.askedRecords)
        assertEquals("""["contacts"]""", engine.bodies("PUT /api/android/templates/m").last().getJSONArray("records").toString())
        val report = report()
        assertEquals(listOf("sms"), report.getJSONArray("needs").words())
        assertEquals(listOf("sms", "contacts"), report.getJSONObject("settings").getJSONArray("records").words())

        store.answered(setOf(PhoneRecord.Messages), setOf(PhoneRecord.Messages))
        assertEquals(0, report().getJSONArray("needs").length())
        assertEquals(listOf("sms", "contacts"), report().getJSONObject("settings").getJSONArray("records").words())
    }

    @Test
    fun aRecordThePersonRefusesIsNotAskedForAgain() {
        take(change { put("records", JSONArray(listOf("contacts", "sms"))) })
        store.answered(setOf(PhoneRecord.Messages), emptySet())
        assertEquals(0, report().getJSONArray("needs").length())
        assertEquals(listOf("contacts"), report().getJSONObject("settings").getJSONArray("records").words())
    }

    @Test
    fun aFolderWaitsUntilTheAppMayReadFiles() {
        files = false
        take(change { put("folders", JSONArray(listOf("DCIM", "Music"))) })
        assertTrue(engine.bodies("POST /api/files/sets").isEmpty())
        val waiting = report()
        assertEquals(listOf("files"), waiting.getJSONArray("needs").words())
        assertEquals(listOf("DCIM", "Music"), waiting.getJSONObject("settings").getJSONArray("folders").words())

        files = true
        report()
        assertEquals("Music", engine.bodies("POST /api/files/sets").single().getString("path"))
        assertTrue(store.askedFolders.isEmpty())
    }

    @Test
    fun theStateFollowsEveryChoiceAServerCanMake() {
        val states = mutableSetOf(report().getString("state"))
        fun moved(change: () -> Unit) {
            change()
            assertTrue(states.add(report().getString("state")))
        }
        moved { store.scheduleOn = false }
        moved { store.timing = Timing(minutes = 5) }
        moved { store.onlyWifi = false }
        moved { store.onlyCharging = false }
        moved { store.minBattery = 10 }
        moved { store.excluded = setOf("a.b") }
        moved { store.records = emptySet() }
        moved { store.accounts = setOf(PhoneRecord.Contacts) }
        moved { engine.answer("GET /api/files", """{"ok":true,"fileSets":[]}""") }
        store.keep = 9
        assertFalse(states.add(report().getString("state")))
        assertNotEquals("", states.first())
    }

    @Test
    fun aChangeTheEngineDoesNotTakeIsUndone() {
        val wanted = change { put("cadence", "daily 05:00") }
        engine.answer("PUT /api/android/templates/m", """{"ok":false,"error":"no"}""")
        assertEquals(Took(Refusal.Failed), take(wanted))
        assertEquals("daily 02:00", store.timing.cadence)
    }
}
