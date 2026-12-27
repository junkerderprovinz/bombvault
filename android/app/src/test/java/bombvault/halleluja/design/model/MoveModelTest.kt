package bombvault.halleluja.design.model

import bombvault.halleluja.design.Phrase
import bombvault.halleluja.design.PhraseError
import bombvault.halleluja.design.RecoveryKey
import bombvault.halleluja.design.engine.EngineApi
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.File

class MoveModelTest {
    private val key = "ab12".repeat(16)
    private val typed = key.uppercase().chunked(8).joinToString(" ")
    private val phrase = Phrase(File("src/main/assets/bip39-english.txt").readLines().filter { it.isNotBlank() })
    private val words = "legal winner thank year wave sausage worth useful legal winner thank yellow"
    private val kept = mutableListOf<ByteArray>()

    private val phone = """{"ok":true,"phone":{"device":"Old phone","at":500,"wifi":true,"records":["sms","contacts"],
        "apps":[{"package":"a.one","label":"One","parts":["apk","data"],"at":500,"bytes":10},
                {"package":"b.two","label":"Two","parts":["data"],"at":400,"bytes":20}],
        "sets":[{"name":"BombVault_Fotos","path":"DCIM","at":500,"bytes":30},{"name":"Card","path":"","at":500,"bytes":40}],
        "settings":{"sched.min":"90","sched.wifi":"false"}}}"""

    private fun engine(root: Boolean, records: Boolean = root) = FakeEngine(
        "GET /api/android/status" to """{"ok":true,"root":$root,"records":$records,"storage":"/storage/emulated/0","run":{}}""",
        "POST /api/repos" to """{"ok":true,"repo":{"id":"old","name":"Old","repo":"Backups"}}""",
        "POST /api/android/move/look" to phone,
        "GET /api/settings" to """{"ok":true,"settings":{}}""",
        "GET /api/android/templates" to """{"ok":true,"templates":[]}""",
        "GET /api/android/move" to """{"ok":true,"move":{"running":false,"step":"files","total":1,"done":1,"installs":1,"errors":[]}}""",
    )

    private fun emptyStore() = PhoneStore(MemoryValues())

    private fun model(engine: FakeEngine, store: PhoneStore): MoveModel {
        return MoveModel(EngineApi(engine), store, "New phone", phrase, ThisPhone(34, listOf("arm64-v8a")), { kept += it }, pollMs = 1)
    }

    private val volume = Volume("phone", File("/storage/emulated/0"))

    @Test
    fun theWordsOfTheOldPhoneOpenItsBackupsAndAreKept() = runBlocking {
        val engine = engine(root = true)
        val m = model(engine, emptyStore())
        m.chooseFolder(volume, listOf("Backups"), "Old")
        m.look(words)
        assertTrue(kept.isEmpty())
        m.start()

        val wanted = RecoveryKey.read(words, phrase).getOrThrow()
        assertEquals(wanted.hex, engine.bodies("POST /api/android/move/look").single().getString("key"))
        assertEquals(wanted.hex, engine.bodies("POST /api/android/move").single().getString("key"))
        assertArrayEquals(wanted.secret, kept.single())
    }

    @Test
    fun aMistypedWordIsRefusedBeforeThePlaceIsAsked() = runBlocking {
        val engine = engine(root = true)
        val m = model(engine, emptyStore())
        m.chooseFolder(volume, listOf("Backups"), "Old")
        m.look(words.replace("sausage", "sausages"))
        assertEquals(MoveProblem.NotAKey, m.state.value.problem)
        assertEquals(PhraseError.UnknownWord("sausages", 6), m.state.value.refused)
        assertTrue(engine.bodies("POST /api/android/move/look").isEmpty())
    }

    @Test
    fun lookingChangesNothingOnThisPhone() = runBlocking {
        val engine = engine(root = true)
        val store = emptyStore()
        val m = model(engine, store)
        m.chooseFolder(volume, listOf("Backups"), "Old")
        m.look(typed)

        assertEquals(MoveStep.Found, m.state.value.step)
        assertEquals(setOf("a.one", "b.two"), m.state.value.apps)
        assertEquals(setOf("BombVault Fotos"), m.state.value.sets)
        assertNull(store.storage)
        assertFalse(store.phoneMode)
        assertTrue(engine.bodies("POST /api/android/move").isEmpty())

        m.cancel()
        assertEquals(1, engine.sent.count { it.first == "DELETE /api/repos/old" })
    }

    @Test
    fun withoutRootOnlyAppsWithTheirInstallerAreOffered() = runBlocking {
        val m = model(engine(root = false), emptyStore())
        m.chooseFolder(volume, listOf("Backups"), "Old")
        m.look(typed)
        assertEquals(setOf("a.one"), m.state.value.apps)
        assertFalse(m.state.value.wifi)
        assertTrue(m.state.value.records.isEmpty())
    }

    @Test
    fun withoutRootTheRecordsAreOfferedWhenTheAppAddsThem() = runBlocking {
        val m = model(engine(root = false, records = true), emptyStore())
        m.chooseFolder(volume, listOf("Backups"), "Old")
        m.look(typed)
        assertEquals(setOf(PhoneRecord.Messages, PhoneRecord.Contacts), m.state.value.records)
        assertFalse(m.state.value.wifi)
    }

    @Test
    fun aMoveThatStoodInForTheSmsAppShowsItsEndAgain() = runBlocking {
        val engine = engine(root = false, records = true)
        engine.answer("GET /api/android/move", """{"ok":true,"move":{"running":false,"errors":["Two: no room"]}}""")
        val store = emptyStore()
        val m = model(engine, store)
        m.chooseFolder(volume, listOf("Backups"), "Old")
        m.look(typed)
        // Android ends the process when the role goes, so all that follows has to be in the store by then.
        var atTheEnd: MoveUi? = null
        m.start { atTheEnd = model(engine, store).state.value }
        assertEquals(MoveStep.Done, atTheEnd!!.step)
        assertEquals(listOf("Two: no room"), atTheEnd!!.job.errors)

        m.seen()
        assertEquals(MoveStep.Where, model(engine, store).state.value.step)
    }

    @Test
    fun theRecordsOfTheOldPhoneCanStayBehindOneByOne() = runBlocking {
        val engine = engine(root = true)
        val m = model(engine, emptyStore())
        m.chooseFolder(volume, listOf("Backups"), "Old")
        m.look(typed)
        assertEquals(setOf(PhoneRecord.Messages, PhoneRecord.Contacts), m.state.value.records)
        m.toggleRecord(PhoneRecord.Messages)
        m.start()
        assertEquals("""["contacts"]""", engine.bodies("POST /api/android/move").single().getJSONArray("records").toString())
    }

    @Test
    fun appsThatDoNotRunHereAreNamedAndStayBehind() = runBlocking {
        val engine = engine(root = true)
        engine.answer(
            "POST /api/android/move/look",
            """{"ok":true,"phone":{"apps":[{"package":"a.one","label":"One","parts":["apk"],"minSdk":34,"abis":["arm64-v8a"]},
                {"package":"b.two","label":"Two","parts":["apk","data"],"minSdk":36},
                {"package":"c.three","label":"Three","parts":["apk"],"minSdk":29,"abis":["x86_64"]}]}}""",
        )
        val m = model(engine, emptyStore())
        m.chooseFolder(volume, listOf("Backups"), "Old")
        m.look(typed)
        assertEquals(listOf("Two", "Three"), m.state.value.unfit.map { it.label })
        assertEquals(setOf("a.one"), m.state.value.apps)
        m.allApps(true)
        assertEquals(setOf("a.one"), m.state.value.apps)
    }

    @Test
    fun theFailuresOfALookAreToldApart() = runBlocking {
        val engine = engine(root = true)
        val m = model(engine, emptyStore())
        m.chooseFolder(volume, listOf("Backups"), "Old")

        m.look("not a key")
        assertEquals(MoveProblem.NotAKey, m.state.value.problem)
        assertTrue(engine.bodies("POST /api/android/move/look").isEmpty())

        for ((code, expected) in listOf(
            "move-wrong-key" to (MoveProblem.WrongKey to MoveStep.Key),
            "move-nothing-found" to (MoveProblem.NothingFound to MoveStep.Where),
            "move-unreachable" to (MoveProblem.Unreachable to MoveStep.Where),
        )) {
            engine.answer("POST /api/android/move/look", """{"ok":false,"code":"$code","error":"no"}""")
            m.look(typed)
            assertEquals(expected, m.state.value.problem to m.state.value.step)
        }
        assertEquals(1, engine.bodies("POST /api/repos").size)
    }

    @Test
    fun aMoveRestoresTheChoiceAndBacksUpToTheSamePlace() = runBlocking {
        val engine = engine(root = true)
        val store = emptyStore()
        val m = model(engine, store)
        m.chooseFolder(volume, listOf("Backups"), "Old")
        m.look(typed)
        m.toggleApp("b.two")
        m.start()

        val asked = engine.bodies("POST /api/android/move").single()
        assertEquals(key, asked.getString("key"))
        assertTrue(kept.isEmpty())
        assertEquals("""["a.one"]""", asked.getJSONArray("apps").toString())
        val set = asked.getJSONArray("sets").getJSONObject(0)
        assertEquals("BombVault_Fotos", set.getString("name"))
        assertEquals(0, set.getJSONArray("excludes").length())
        assertTrue(asked.getBoolean("confirm"))

        assertEquals(MoveStep.Done, m.state.value.step)
        assertNull(m.state.value.problem)
        assertEquals("old", store.storage?.repo)
        assertTrue(store.keyWritten && store.phoneMode)
        assertEquals(90, store.timing.minutes)
        assertEquals("old", engine.bodies("POST /api/android/templates").single().getString("repo"))

        m.cancel()
        assertEquals(0, engine.sent.count { it.first.startsWith("DELETE") })
    }

    @Test
    fun aPhoneWithBackupsOfItsOwnKeepsItsPlace() = runBlocking {
        val engine = engine(root = true)
        engine.answer("POST /api/android/move", """{"ok":false,"code":"adopt-own-backups","error":"no"}""")
        val store = phoneStore()
        val m = model(engine, store)
        m.chooseFolder(volume, listOf("Backups"), "Old")
        m.look(typed)
        m.start()
        assertEquals(MoveProblem.OwnBackups, m.state.value.problem)
        assertEquals(MoveStep.Found, m.state.value.step)
        assertEquals("r1", store.storage?.repo)
    }

    @Test
    fun backLeadsOverTheKeyToThePlaceAndTakesItOutAgain() = runBlocking {
        val engine = engine(root = true)
        val m = model(engine, emptyStore())
        m.chooseFolder(volume, listOf("Backups"), "Old")
        m.look(typed)

        assertTrue(m.back())
        assertEquals(MoveStep.Key, m.state.value.step)
        assertTrue(m.back())
        assertEquals(MoveStep.Where, m.state.value.step)
        assertEquals(1, engine.sent.count { it.first == "DELETE /api/repos/old" })
        assertFalse(m.back())
    }

    @Test
    fun allFoldersAreTheOnesThatCanBePutBack() = runBlocking {
        val m = model(engine(root = true), emptyStore())
        m.chooseFolder(volume, listOf("Backups"), "Old")
        m.look(typed)
        m.allSets(false)
        assertEquals(emptySet<String>(), m.state.value.sets)
        m.allSets(true)
        assertEquals(setOf("BombVault Fotos"), m.state.value.sets)
    }

    @Test
    fun lookingAgainAfterRootWasAllowedOffersEveryApp() = runBlocking {
        val engine = engine(root = false)
        val m = model(engine, emptyStore())
        m.chooseFolder(volume, listOf("Backups"), "Old")
        m.look(typed)
        assertEquals(setOf("a.one"), m.state.value.apps)

        engine.answer("GET /api/android/status", """{"ok":true,"root":true,"storage":"/storage/emulated/0","run":{}}""")
        m.lookAgain()
        assertEquals(setOf("a.one", "b.two"), m.state.value.apps)
        assertEquals(2, engine.bodies("POST /api/android/move/look").size)
    }
}
