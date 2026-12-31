package bombvault.halleluja.design.model

import bombvault.halleluja.design.Answer
import bombvault.halleluja.design.engine.EngineApi
import kotlinx.coroutines.runBlocking
import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder

class PlanVisitsTest {
    @get:Rule
    val folder = TemporaryFolder()

    private val engine = FakeEngine(
        "GET /api/android/status" to """{"ok":true,"root":false,"records":true}""",
        "GET /api/settings" to """{"ok":true,"settings":{}}""",
    )
    private val store = phoneStore()
    private var key: ByteArray? = byteArrayOf(1)
    private val servers = PlanServers(MemoryValues()) { key }

    /** A server that hands out [wanted] until the phone says what became of it. */
    private var wanted: JSONObject? = null
    private var answers = true
    private var known = true
    private val heard = mutableListOf<JSONObject>()
    private var meanwhile = {}

    private fun server(body: String): Answer? {
        if (!answers) return null
        if (!known) return Answer(404, "")
        val said = JSONObject(body)
        heard += said
        if (said.optJSONObject("outcome")?.optString("id") == wanted?.optString("id")) wanted = null
        meanwhile()
        return Answer(200, JSONObject().put("ok", true).put("wanted", wanted ?: JSONObject.NULL).toString())
    }

    private val told = mutableListOf<Took>()
    private val visits by lazy {
        PlanVisits(
            RemotePlan(EngineApi(engine), store, "Pixel", folder.root) { true }, servers,
            tell = { _, body -> server(body) }, onTaken = { _, took -> told += took }, clock = { 500 },
        )
    }

    private fun visit() = runBlocking { visits.visit("attic") }

    private fun want(cadence: String) {
        visit()
        wanted = JSONObject().put("id", "w1").put("state", heard.last().getString("state")).put("settings", JSONObject().put("cadence", cadence))
        heard.clear()
    }

    @Test
    fun aServerNobodyAgreedToHearsNothing() {
        visit()
        assertTrue(heard.isEmpty())
    }

    @Test
    fun aChangeGoesInAndTheServerHearsSoRightAway() {
        servers.agree("attic")
        want("daily 05:00")
        visit()
        assertEquals("daily 05:00", store.timing.cadence)
        assertEquals("taken", heard.last().getJSONObject("outcome").getString("result"))
        assertEquals("daily 05:00", heard.last().getJSONObject("settings").getString("cadence"))
        assertEquals(listOf(Took(schedule = true)), told)
        assertEquals(PlanNote("w1", null, 500, told = true), servers.note("attic"))
        heard.clear()
        visit()
        assertFalse(heard.single().has("outcome"))
    }

    @Test
    fun aRefusalTellsWhyAndLeavesThePhoneAlone() {
        servers.agree("attic")
        want("daily 05:00")
        store.minBattery = 40
        visit()
        assertEquals("daily 02:00", store.timing.cadence)
        val outcome = heard.last().getJSONObject("outcome")
        assertEquals("refused changed", outcome.getString("result") + " " + outcome.getString("reason"))
        assertTrue(told.isEmpty())
        assertEquals(Refusal.Changed, servers.note("attic")?.refused)
    }

    @Test
    fun whatBecameOfAChangeIsToldLaterWhenTheServerWentAway() {
        servers.agree("attic")
        want("daily 05:00")
        meanwhile = { answers = false }
        visit()
        assertEquals("daily 05:00", store.timing.cadence)
        assertFalse(servers.note("attic")!!.told)

        meanwhile = {}
        answers = true
        visit()
        assertEquals("taken", heard.last().getJSONObject("outcome").getString("result"))
        assertEquals(1, told.size)
        assertTrue(servers.note("attic")!!.told)
    }

    @Test
    fun takingTheConsentBackStopsAChangeThatIsOnItsWay() {
        servers.agree("attic")
        want("daily 05:00")
        meanwhile = { servers.withdraw("attic") }
        visit()
        assertEquals("daily 02:00", store.timing.cadence)
        assertNull(servers.note("attic"))
    }

    @Test
    fun aServerHearsOnceThatItMayNotAnyMore() {
        servers.agree("attic")
        servers.withdraw("attic")
        answers = false
        visit()
        answers = true
        visit()
        visit()
        assertEquals("""{"allowed":false}""", heard.single().toString())
    }

    @Test
    fun aServerWithAnotherKeyIsNotTheOneThePersonAgreedTo() {
        servers.agree("attic")
        assertTrue(servers.mayChange("attic"))
        key = byteArrayOf(2)
        assertFalse(servers.mayChange("attic"))
        visit()
        assertTrue(heard.isEmpty())
    }

    @Test
    fun leavingTheGroupEndsEveryConsent() {
        servers.agree("attic")
        servers.forgetAll()
        assertFalse(servers.mayChange("attic"))
        visit()
        assertTrue(heard.isEmpty())
    }

    @Test
    fun aServerWithoutThisRouteIsLeftInPeace() {
        servers.agree("attic")
        known = false
        visit()
        assertTrue(told.isEmpty())
        assertTrue(servers.mayChange("attic"))
    }

    @Test
    fun aPhoneVisitsAfterARunAndNowAndThenOnTheCharger() {
        val times = VisitTimes()
        val hour = 3_600_000L
        assertFalse(times.due(busy = false, plugged = false, at = 0))
        assertFalse(times.due(busy = true, plugged = true, at = 1))
        assertTrue(times.due(busy = false, plugged = false, at = 2))
        assertFalse(times.due(busy = false, plugged = false, at = 3 * hour))
        assertTrue(times.due(busy = false, plugged = true, at = 3 * hour))
        assertFalse(times.due(busy = false, plugged = true, at = 3 * hour + 15_000))
        assertTrue(times.due(busy = false, plugged = true, at = 4 * hour))
    }
}
