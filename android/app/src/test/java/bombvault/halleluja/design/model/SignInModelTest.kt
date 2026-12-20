package bombvault.halleluja.design.model

import bombvault.halleluja.design.engine.Choice
import bombvault.halleluja.design.engine.EngineApi
import bombvault.halleluja.design.engine.Question
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class SignInModelTest {
    private val opened = mutableListOf<String>()
    private val engine = FakeEngine(
        "POST /api/android/signin" to """{"ok":true,"url":"http://127.0.0.1:53682/auth?state=x"}""",
        "GET /api/android/signin" to """{"ok":true,"phase":"waiting"}""",
        "GET /api/android/signin" to """{"ok":true,"phase":"done"}""",
        "POST /api/android/connect" to """{"ok":true,"location":"rclone:gdrive:","account":"anna@example.org","question":null}""",
    )

    private fun model(browser: Boolean = true, zone: String = "Europe/Berlin") =
        SignInModel(EngineApi(engine), "Connected", "That did not work", { opened += it; browser }, zone, pollMs = 1)

    @Test
    fun theBrowserOpensAndTheStorageIsThereAfterwards() = runBlocking {
        val m = model()
        m.start("gdrive")
        assertEquals(listOf("http://127.0.0.1:53682/auth?state=x"), opened)
        assertEquals(SignInStep.Done("rclone:gdrive:", "anna@example.org"), m.state.value)
        assertEquals("Connected", engine.bodies("POST /api/android/signin").single().getString("done"))
        assertEquals("gdrive", engine.bodies("POST /api/android/connect").single().getString("provider"))
    }

    @Test
    fun aStorageWithSeveralDrivesIsAskedAbout() = runBlocking {
        engine.answer(
            "POST /api/android/connect",
            """{"ok":true,"location":"","question":{"name":"config_driveid","choices":[{"value":"d1","help":"Own"},{"value":"d2","help":"Team"}]}}""",
            """{"ok":true,"location":"rclone:onedrive:","question":null}""",
        )
        val m = model()
        m.start("onedrive")
        assertEquals(SignInStep.Choose(Question("config_driveid", listOf(Choice("d1", "Own"), Choice("d2", "Team")))), m.state.value)
        m.answer("d2")
        assertEquals("d2", engine.bodies("POST /api/android/connect").last().getJSONObject("settings").getString("config_driveid"))
        assertEquals(SignInStep.Done("rclone:onedrive:", ""), m.state.value)
    }

    @Test
    fun aPlaceIsSignedIntoAgainInTheBrowser() = runBlocking {
        val m = model()
        m.renew(Storage("gdrive", "Google Drive/BombVault", "r7"))
        assertEquals(SignInStep.Renewed("anna@example.org"), m.state.value)
        assertEquals("gdrive", engine.bodies("POST /api/android/signin").single().getString("provider"))
        assertEquals("r7", engine.bodies("POST /api/android/connect").single().getString("repo"))

        m.start("gdrive")
        assertFalse(engine.bodies("POST /api/android/connect").last().has("repo"))
    }

    @Test
    fun theAccountWithoutTheBackupsIsToldApart() = runBlocking {
        engine.answer("POST /api/android/connect", """{"ok":false,"error":"another account","code":"other-account"}""")
        val m = model()
        m.renew(Storage("gdrive", "Google Drive/BombVault", "r7"))
        assertEquals(SignInStep.Failed(SignInFault.OtherAccount), m.state.value)
    }

    @Test
    fun aSignInThatWasTurnedDownConnectsNothing() = runBlocking {
        engine.answer("GET /api/android/signin", """{"ok":true,"phase":"failed","reason":"access_denied"}""")
        val m = model()
        m.start("dropbox")
        assertEquals(SignInStep.Failed(SignInFault.Cancelled), m.state.value)
        assertTrue(engine.bodies("POST /api/android/connect").isEmpty())
    }

    @Test
    fun aStorageThatDoesNotAnswerSaysSo() = runBlocking {
        engine.answer("POST /api/android/connect", """{"ok":false,"error":"no quota"}""")
        val m = model()
        m.start("box")
        assertEquals(SignInStep.Failed(SignInFault.Unreachable), m.state.value)
    }

    @Test
    fun aPhoneWithoutABrowserGivesTheSignInUp() = runBlocking {
        val m = model(browser = false)
        m.start("box")
        assertEquals(SignInStep.Failed(SignInFault.NoBrowser), m.state.value)
        assertEquals(1, engine.bodies("DELETE /api/android/signin").size)
    }

    @Test
    fun zohoIsAskedInTheRegionThePhoneIsIn() = runBlocking {
        fun region(zone: String) = runBlocking {
            model(zone = zone).start("zoho")
            engine.bodies("POST /api/android/signin").last().getJSONObject("settings").getString("region")
        }
        assertEquals(listOf("eu", "in", "com.au", "com"), listOf("Europe/Berlin", "Asia/Kolkata", "Australia/Perth", "America/Denver").map(::region))
        model().start("box")
        assertFalse(engine.bodies("POST /api/android/signin").last().getJSONObject("settings").has("region"))
    }

    @Test
    fun cancellingEndsItInTheEngineToo() = runBlocking {
        val m = model()
        m.cancel()
        assertEquals(1, engine.bodies("DELETE /api/android/signin").size)
        assertEquals(SignInStep.Idle, m.state.value)
    }
}
