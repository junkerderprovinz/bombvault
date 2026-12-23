package bombvault.halleluja.design.model

import bombvault.halleluja.design.engine.CheckJob
import bombvault.halleluja.design.engine.EngineApi
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Test

class CheckModelTest {
    private fun job(running: Boolean, error: String = "", endedAt: Long = 0) =
        """{"ok":true,"check":{"running":$running,"repo":"r1","error":"$error","endedAt":$endedAt}}"""

    @Test
    fun aCheckIsFollowedToItsEnd() = runBlocking {
        val engine = FakeEngine("GET /api/android/check" to job(true), "GET /api/android/check" to job(false, "pack 1a is damaged", 9))
        val m = CheckModel(EngineApi(engine), phoneStore(), pollMs = 1)
        m.start()
        assertEquals("r1", engine.bodies("POST /api/android/check").single().getString("repo"))
        assertEquals(CheckJob(repo = "r1", error = "pack 1a is damaged", endedAt = 9), m.state.value)
    }

    @Test
    fun aCheckOfAnotherPlaceSaysNothingAboutThisOne() = runBlocking {
        val m = CheckModel(EngineApi(FakeEngine("GET /api/android/check" to job(false, endedAt = 9))), phoneStore().also { it.storage = Storage("local", "Card", "r2") }, pollMs = 1)
        m.follow()
        assertEquals(CheckJob(), m.state.value)
    }
}
