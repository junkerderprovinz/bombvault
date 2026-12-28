package bombvault.halleluja.design.model

import bombvault.halleluja.design.engine.EngineApi
import bombvault.halleluja.design.engine.EngineRefused
import kotlinx.coroutines.runBlocking
import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Assert.fail
import org.junit.Test

class BackupNowTest {
    private fun status(root: Boolean, records: Boolean) = """{"ok":true,"root":$root,"records":$records,"storageAccess":true,"storage":"/s","run":{"running":false}}"""

    private fun engine(root: Boolean, records: Boolean = root) = FakeEngine(
        "GET /api/android/status" to status(root, records),
        "GET /api/android/apps" to """{"ok":true,"apps":[{"package":"a.one","label":"One"}]}""",
        "GET /api/android/wifi" to """{"ok":true,"saved":3}""",
        "GET /api/files" to """{"ok":true,"fileSets":[{"id":"s1","name":"DCIM","path":"DCIM"},{"id":"s2","name":"Music","path":"Music"}]}""",
    )

    private fun backup(engine: FakeEngine, store: PhoneStore = phoneStore()) =
        BackupNow(EngineApi(engine), store, "My phone")

    private fun sent(engine: FakeEngine): JSONObject = engine.bodies("POST /api/android/apps/backup").single()

    @Test
    fun appsNetworksAndFoldersAreOneRun() = runBlocking {
        val engine = engine(root = true)
        assertTrue(backup(engine).start())
        assertEquals("My phone", engine.bodies("PUT /api/android/choices").single().getString("device"))
        val body = sent(engine)
        assertEquals("""["a.one"]""", body.getJSONArray("packages").toString())
        assertEquals("""["apk","data","devdata","extdata","media","perms"]""", body.getJSONArray("parts").toString())
        assertEquals("""["s1","s2"]""", body.getJSONArray("folders").toString())
        assertTrue(body.getBoolean("wifi"))
        assertEquals("""["sms","calls","contacts","calendar"]""", body.getJSONArray("records").toString())
    }

    @Test
    fun rootTakesTheChosenRecords() = runBlocking {
        val engine = engine(root = true)
        backup(engine, phoneStore().also { it.records = setOf(PhoneRecord.Calls) }).start()
        assertEquals("""["calls"]""", sent(engine).getJSONArray("records").toString())
    }

    @Test
    fun withoutRootTheChosenRecordsGoAlongThatAndroidAllowed() = runBlocking {
        val engine = engine(root = false, records = true)
        val store = phoneStore().also { it.records = setOf(PhoneRecord.Calls, PhoneRecord.Contacts) }
        store.answered(asked = setOf(PhoneRecord.Messages, PhoneRecord.Calls), granted = setOf(PhoneRecord.Messages, PhoneRecord.Calls))
        backup(engine, store).start()
        assertEquals("""["calls"]""", sent(engine).getJSONArray("records").toString())
    }

    @Test
    fun accountsAreReadOnlyForTheRecordsThatGoAlong() = runBlocking {
        val engine = engine(root = true)
        backup(engine, phoneStore().also { it.records = setOf(PhoneRecord.Contacts); it.accounts = setOf(PhoneRecord.Contacts, PhoneRecord.Calendar) }).start()
        assertEquals("""["contacts"]""", sent(engine).getJSONArray("accounts").toString())
    }

    @Test
    fun recordsStayOutWhenTheEngineCannotReachThem() = runBlocking {
        val engine = engine(root = false)
        backup(engine, phoneStore().also { it.answered(setOf(PhoneRecord.Calls), setOf(PhoneRecord.Calls)) }).start()
        assertEquals("[]", sent(engine).getJSONArray("records").toString())
    }

    @Test
    fun permissionsStayOutForTheAppsThatLeaveThemOut() = runBlocking {
        val engine = engine(root = true)
        backup(engine, phoneStore().also { it.withoutPermissions = setOf("a.one") }).start()
        assertEquals("""["a.one"]""", sent(engine).getJSONArray("withoutPermissions").toString())
    }

    @Test
    fun theChosenNumberOfBackupsGoesAlong() = runBlocking {
        val engine = engine(root = true)
        backup(engine, phoneStore().also { it.keep = 7 }).start()
        assertEquals(7, sent(engine).getInt("keep"))
    }

    @Test
    fun withoutRootOnlyTheInstallersAreAskedFor() = runBlocking {
        val engine = engine(root = false)
        assertTrue(backup(engine).start())
        assertEquals("""["apk"]""", sent(engine).getJSONArray("parts").toString())
        assertFalse(sent(engine).getBoolean("wifi"))
    }

    @Test
    fun networksThatCannotBeReadAreToldAndHoldNothingUp() = runBlocking {
        val engine = engine(root = true)
        engine.answer("GET /api/android/wifi", """{"ok":false,"error":"no"}""")
        assertFalse(backup(engine).start())
        assertFalse(sent(engine).getBoolean("wifi"))
    }

    @Test
    fun networksStayOutWhenTheirSwitchIsOff() = runBlocking {
        val engine = engine(root = true)
        assertTrue(backup(engine, phoneStore().also { it.wifi = false }).start())
        assertFalse(sent(engine).getBoolean("wifi"))
    }

    @Test
    fun aRefusalReachesTheCaller() = runBlocking {
        val engine = engine(root = false)
        engine.answer("POST /api/android/apps/backup", """{"ok":false,"error":"another app run is going"}""")
        try {
            backup(engine).start()
            fail("a refused backup looked like a started one")
        } catch (e: EngineRefused) {
            assertEquals("another app run is going", e.message)
        }
    }

    @Test
    fun aPhoneWithoutAPlaceIsNotReady() {
        assertFalse(backup(engine(false), PhoneStore(MemoryValues())).ready)
        assertTrue(backup(engine(false)).ready)
    }
}
