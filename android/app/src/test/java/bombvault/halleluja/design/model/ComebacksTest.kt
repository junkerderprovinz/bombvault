package bombvault.halleluja.design.model

import bombvault.halleluja.design.engine.EngineApi
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

class ComebacksTest {
    private fun version(id: Long, part: String, at: Long) = """{"id":$id,"package":"org.chat","part":"$part","at":$at,"label":"Chat"}"""

    private fun engine(vararg versions: String, root: Boolean = true, runs: String = "") = FakeEngine(
        "GET /api/android/status" to """{"ok":true,"root":$root}""",
        "GET /api/android/runs" to """{"ok":true,"runs":[$runs]}""",
        "GET /api/android/apps/org.chat/versions" to """{"ok":true,"versions":[${versions.joinToString(",")}]}""",
    )

    private fun look(engine: FakeEngine) = runBlocking { Comebacks(EngineApi(engine)) { 1000 }.of("org.chat") }

    @Test
    fun theNewestDataOfAnAppIsOfferedWithoutTheAppItself() {
        val found = look(engine(version(9, "apk", 500), version(8, "data", 500), version(7, "perms", 500), version(3, "data", 100), version(2, "media", 100)))
        assertEquals(Comeback("org.chat", "Chat", 500, listOf(8, 7, 2)), found)
    }

    @Test
    fun withoutRootThereIsNothingToOffer() = assertNull(look(engine(version(8, "data", 500), root = false)))

    @Test
    fun anAppWithoutDataInABackupIsNotMentioned() = assertNull(look(engine(version(9, "apk", 500), version(7, "perms", 500))))

    @Test
    fun anAppBombVaultJustBroughtBackIsNotOfferedAgain() {
        val restore = """{"id":"1","kind":"restore","status":"%s","startedAt":900,"finishedAt":%d}"""
        assertNull(look(engine(version(8, "data", 500), runs = restore.format("running", 0))))
        assertNull(look(engine(version(8, "data", 500), runs = restore.format("success", 980))))
        assertEquals(500L, look(engine(version(8, "data", 500), runs = restore.format("success", 910)))?.at)
    }
}
