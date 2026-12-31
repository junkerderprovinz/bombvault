package bombvault.halleluja.design.model

import bombvault.halleluja.design.engine.CheckJob
import bombvault.halleluja.design.engine.EngineApi
import bombvault.halleluja.design.engine.EngineRefused
import bombvault.halleluja.design.engine.Failure
import bombvault.halleluja.design.engine.LastCheck
import bombvault.halleluja.design.engine.PlaceCheck
import bombvault.halleluja.design.engine.Reply
import bombvault.halleluja.design.engine.Transport
import kotlinx.coroutines.delay
import kotlinx.coroutines.joinAll
import kotlinx.coroutines.launch
import kotlinx.coroutines.runBlocking
import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertThrows
import org.junit.Assert.assertTrue
import org.junit.Test

class CheckModelTest {
    private fun answer(running: Boolean, damaged: Boolean = false, error: String = "", endedAt: Long = 0, last: String = "") =
        """{"ok":true,"auto":true,"percent":5$last,"check":{"running":$running,"repo":"r1","damaged":$damaged,"error":"$error","endedAt":$endedAt}}"""

    private fun last(at: Long, damaged: Boolean) = ""","last":{"at":$at,"damaged":$damaged,"automatic":true}"""

    private fun model(engine: FakeEngine, store: PhoneStore = phoneStore()) = CheckModel(EngineApi(engine), store, pollMs = 1)

    @Test
    fun aCheckIsFollowedToItsEnd() = runBlocking {
        val engine = FakeEngine(
            "GET /api/android/check" to answer(true),
            "GET /api/android/check" to answer(false, damaged = true, error = "pack 1a is damaged", endedAt = 9, last = last(9, true)),
        )
        val m = model(engine)
        m.start()
        assertEquals("r1", engine.bodies("POST /api/android/check").single().getString("repo"))
        val job = CheckJob(repo = "r1", damaged = true, failure = Failure("pack 1a is damaged"), endedAt = 9)
        assertEquals(PlaceCheck(job, LastCheck(9, true)), m.state.value)
        assertFalse(m.state.value.job.unfinished)
    }

    @Test
    fun aCheckThatCouldNotReadThePlaceKeepsTheResultBeforeIt() = runBlocking {
        val m = model(FakeEngine("GET /api/android/check" to answer(false, error = "no route to host", endedAt = 20, last = last(9, false))))
        m.follow()
        assertTrue(m.state.value.job.unfinished)
        assertEquals(LastCheck(9, false), m.state.value.last)
    }

    @Test
    fun aCheckOfAnotherPlaceSaysNothingAboutThisOne() = runBlocking {
        val m = model(FakeEngine("GET /api/android/check" to answer(false, endedAt = 9)), phoneStore().also { it.storage = Storage("local", "Card", "r2") })
        m.follow()
        assertEquals(PlaceCheck(), m.state.value)
    }

    @Test
    fun theMonthlyCheckIsSwitchedOffInTheEngine() = runBlocking {
        val engine = FakeEngine("PUT /api/android/check" to """{"ok":true}""")
        val m = model(engine)
        m.setAuto(false)
        assertEquals(false, engine.bodies("PUT /api/android/check").single().getBoolean("auto"))
        assertFalse(m.state.value.auto)
    }

    @Test
    fun theShareIsSetWithoutTheSwitch() = runBlocking {
        val engine = FakeEngine("PUT /api/android/check" to """{"ok":true}""")
        val m = model(engine)
        m.setPercent(40)
        assertEquals("""{"percent":40}""", engine.bodies("PUT /api/android/check").single().toString())
        assertEquals(40, m.state.value.percent)
    }

    @Test
    fun aShareTheEngineRefusesIsNotShown() = runBlocking {
        val m = model(FakeEngine("PUT /api/android/check" to """{"ok":false,"error":"no"}"""))
        assertThrows(EngineRefused::class.java) { runBlocking { m.setPercent(40) } }
        assertEquals(5, m.state.value.percent)
    }

    @Test
    fun theLastOfTwoSharesTypedInARowStays() = runBlocking {
        val sent = mutableListOf<Int>()
        val slowAtFirst = object : Transport {
            override suspend fun send(method: String, path: String, body: String?): Reply {
                val percent = JSONObject(body!!).getInt("percent")
                if (percent == 2) delay(20)
                sent += percent
                return Reply(200, """{"ok":true}""")
            }
        }
        val m = CheckModel(EngineApi(slowAtFirst), phoneStore())
        listOf(launch { m.setPercent(2) }, launch { m.setPercent(25) }).joinAll()
        assertEquals(listOf(2, 25), sent)
        assertEquals(25, m.state.value.percent)
    }
}
