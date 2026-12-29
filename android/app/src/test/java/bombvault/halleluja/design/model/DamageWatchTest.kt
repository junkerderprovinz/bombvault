package bombvault.halleluja.design.model

import bombvault.halleluja.design.engine.EngineApi
import bombvault.halleluja.design.engine.LastCheck
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Test

class DamageWatchTest {
    private val said = mutableListOf<LastCheck?>()
    private val asked = "GET /api/android/check"

    private fun answer(last: String = "", error: String = "") =
        """{"ok":true,"auto":true$last,"check":{"running":false,"repo":"r1","error":"$error"}}"""

    private fun checked(at: Long, damaged: Boolean) = answer(""","last":{"at":$at,"damaged":$damaged}""")

    @Test
    fun damageIsToldOnceAndTakenBackWhenTheBackupsAreWhole() = runBlocking {
        val store = phoneStore()
        val engine = FakeEngine(asked to checked(9, true))
        repeat(2) { DamageWatch(EngineApi(engine), store, { said += it }).check() }
        assertEquals(listOf(LastCheck(9, true)), said)
        engine.answer(asked, checked(20, false))
        DamageWatch(EngineApi(engine), store, { said += it }).check()
        assertEquals(listOf(LastCheck(9, true), null), said)
    }

    @Test
    fun aCheckThatDidNotGetThroughIsNoReasonToWarn() = runBlocking {
        for (reply in listOf(answer(), answer(error = "no route to host"), checked(9, false))) {
            DamageWatch(EngineApi(FakeEngine(asked to reply)), phoneStore(), { said += it }).check()
        }
        assertEquals(emptyList<LastCheck?>(), said)
    }
}
