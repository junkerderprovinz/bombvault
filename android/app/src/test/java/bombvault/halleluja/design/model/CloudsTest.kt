package bombvault.halleluja.design.model

import bombvault.halleluja.design.R
import bombvault.halleluja.design.engine.Choice
import bombvault.halleluja.design.engine.EngineApi
import bombvault.halleluja.design.engine.Question
import bombvault.halleluja.design.ui.CloudProviders
import bombvault.halleluja.design.ui.ObjectStores
import kotlinx.coroutines.runBlocking
import org.json.JSONArray
import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.File

class CloudsTest {
    /** The backend behind a service where rclone has another name for it. */
    private val backends = mapOf(
        "gdrive" to "drive", "icloud" to "iclouddrive", "premiumize" to "premiumizeme",
        "nextcloud" to "webdav", "owncloud" to "webdav", "opencloud" to "webdav", "oxicloud" to "webdav",
    )

    private val rclone: Map<String, Map<String, JSONObject>> =
        JSONArray(File("../../internal/remotes/testdata/rclone-1.76.1-providers.json").readText()).objects().associate { b ->
            b.getString("Name") to b.getJSONArray("Options").objects().associateBy { it.getString("Name") }
        }

    private fun JSONArray.objects() = (0 until length()).map(::getJSONObject)

    private val engine = FakeEngine("POST /api/android/connect" to """{"ok":true,"location":"rclone:fichier:","question":null}""")
    private val model = CloudModel(EngineApi(engine))

    @Test
    fun everyFieldIsASettingOfTheShippedRclone() {
        for (service in Clouds.all) {
            val options = rclone.getValue(backends[service.id] ?: service.id)
            for (field in service.fields) {
                // SugarSync trades the password in its setup and has no option for it.
                if (service.id == "sugarsync" && field.option == "password") continue
                assertNotNull("${service.id} ${field.option}", options[field.option])
            }
        }
    }

    @Test
    fun everyPasswordIsHidden() {
        for (service in Clouds.all) for (field in service.fields) {
            val option = rclone.getValue(backends[service.id] ?: service.id)[field.option]
            if (option?.optBoolean("IsPassword") == true) assertTrue("${service.id} ${field.option}", field.secret)
        }
        assertTrue(Clouds.of("fichier")!!.fields.single().secret)
    }

    @Test
    fun aServiceIsSignedIntoInTheBrowserOrInAForm() {
        assertTrue(Clouds.of("kdrive")!!.inBrowser && Clouds.of("premiumize")!!.inBrowser)
        for (service in Clouds.all) assertEquals(service.id, !service.inBrowser, service.fields.any { it.secret })
    }

    @Test
    fun everyTileConnectsOrSaysWhyItCannot() {
        val tiles = CloudProviders.map { it.id }
        for (id in tiles) assertTrue(id, Clouds.of(id) != null || Clouds.reasonAgainst(id) != null)
        for (store in ObjectStores) assertTrue(store.id, Clouds.of(store.id) != null || store.place.isNotEmpty())
        for (service in Clouds.all) assertTrue(service.id, service.id in tiles + ObjectStores.map { it.id })
    }

    @Test
    fun anObjectStoreWithoutS3SignsInWithItsOwnKeys() {
        fun options(id: String) = Clouds.of(id)!!.fields.map { it.option }
        assertEquals(listOf("account", "key"), options("azureblob"))
        assertEquals(listOf("account", "key", "share_name"), options("azurefiles"))
        assertEquals(listOf("auth", "user", "key", "tenant", "domain"), options("swift"))
        assertEquals(listOf("api_url", "api_password"), options("sia"))
        assertEquals(listOf("host", "account", "secret"), options("netstorage"))
        val swift = Clouds.of("swift")!!
        assertTrue(swift.ready(mapOf("auth" to "https://auth.example.org/v3", "user" to "anna", "key" to "x")))
        assertFalse(swift.ready(mapOf("auth" to "https://auth.example.org/v3", "user" to "anna")))
    }

    @Test
    fun theObjectStoresStandInAlphabeticalOrder() {
        val names = ObjectStores.map { it.name.lowercase() }
        assertEquals(names.sorted(), names)
        assertEquals(29, ObjectStores.size)
    }

    @Test
    fun aPhotoServiceSaysWhyItHoldsNoBackups() {
        assertEquals(null, Clouds.of("googlephotos"))
        assertEquals(R.string.cloud_no_photos, Clouds.reasonAgainst("googlephotos"))
    }

    @Test
    fun theKeyGoesToTheEngineUnderTheNameRcloneHas() = runBlocking {
        model.connect(Clouds.of("fichier")!!, mapOf("api_key" to "  ab12 "))
        val sent = engine.bodies("POST /api/android/connect").single()
        assertEquals("fichier", sent.getString("provider"))
        assertEquals("ab12", sent.getJSONObject("settings").getString("api_key"))
        assertEquals(CloudStep.Done("rclone:fichier:", ""), model.state.value)
    }

    @Test
    fun aPasswordKeepsItsSpacesAndAnEmptyFieldStaysAway() = runBlocking {
        model.connect(Clouds.of("mega")!!, mapOf("user" to "anna@example.org", "pass" to " a b ", "2fa" to ""))
        val sent = engine.bodies("POST /api/android/connect").single().getJSONObject("settings")
        assertEquals(" a b ", sent.getString("pass"))
        assertFalse(sent.has("2fa"))
    }

    @Test
    fun aFormIsReadyOnceEverythingItNeedsIsFilledIn() {
        val mega = Clouds.of("mega")!!
        assertFalse(mega.ready(mapOf("user" to "anna@example.org")))
        assertTrue(mega.ready(mapOf("user" to "anna@example.org", "pass" to "pw")))
    }

    @Test
    fun oxiCloudIsReachedAsWebDav() = runBlocking {
        model.connect(Clouds.of("oxicloud")!!, mapOf("url" to "https://cloud.example.org", "user" to "anna", "pass" to "pw"))
        assertEquals("webdav", engine.bodies("POST /api/android/connect").single().getString("provider"))
    }

    @Test
    fun aCodeIsAskedForAndCanBeTypedAgain() = runBlocking {
        engine.answer(
            "POST /api/android/connect",
            """{"ok":true,"location":"","question":{"name":"config_2fa","choices":null}}""",
            """{"ok":false,"error":"invalid code"}""",
            """{"ok":true,"location":"rclone:icloud:","question":null}""",
        )
        model.connect(Clouds.of("icloud")!!, mapOf("apple_id" to "anna@example.org", "password" to "pw"))
        val question = Question("config_2fa", emptyList())
        assertEquals(CloudStep.Ask(question, R.string.cloud_ask_icloud), model.state.value)

        model.answer("111111")
        assertEquals(CloudStep.Ask(question, R.string.cloud_ask_icloud, refused = true), model.state.value)
        model.answer(" 123456 ")

        val last = engine.bodies("POST /api/android/connect").last().getJSONObject("settings")
        assertEquals("123456", last.getString("config_2fa"))
        assertEquals("anna@example.org", last.getString("apple_id"))
        assertEquals(CloudStep.Done("rclone:icloud:", ""), model.state.value)
    }

    @Test
    fun everyQuestionHasItsWords() {
        assertEquals(R.string.cloud_ask_code, askText("internxt", Question("config_2fa", emptyList())))
        assertEquals(R.string.cloud_ask_code, askText("icloud", Question("config_2fa_sms", emptyList())))
        assertEquals(R.string.cloud_ask_number, askText("icloud", Question("config_2fa_phone", listOf(Choice("1_sms", "**12")))))
        assertEquals(R.string.cloud_ask_drive, askText("kdrive", Question("drive_id", emptyList())))
        assertEquals(R.string.ui_signin_pick, askText("onedrive", Question("config_driveid", listOf(Choice("a", "Own")))))
    }

    private val place = Storage("icloud", "iCloud Drive/BombVault", "r7")

    @Test
    fun theLoginOfAPlaceIsRenewedWithoutAskingForAPlace() = runBlocking {
        engine.answer(
            "POST /api/android/connect",
            """{"ok":true,"location":"","question":{"name":"config_2fa","choices":null}}""",
            """{"ok":true,"location":"rclone:icloud:BombVault","question":null}""",
        )
        model.renew(place, mapOf("apple_id" to "anna@example.org", "password" to "pw"))
        assertEquals(CloudStep.Ask(Question("config_2fa", emptyList()), R.string.cloud_ask_icloud), model.state.value)
        model.answer("123456")

        assertEquals(CloudStep.Renewed(""), model.state.value)
        val sent = engine.bodies("POST /api/android/connect")
        assertEquals(listOf("r7", "r7"), sent.map { it.getString("repo") })
        assertEquals("icloud", sent.last().getString("provider"))
    }

    @Test
    fun aPlaceAsksAgainOnlyForWhatSignsIn() {
        val mega = Clouds.of("mega")!!
        assertEquals(listOf("pass", "2fa"), mega.renewing.map { it.option })
        assertFalse(mega.readyToRenew(mapOf("pass" to " ", "2fa" to "123456")))
        assertTrue(mega.readyToRenew(mapOf("pass" to "new")))
        for (service in Clouds.all) assertEquals(service.id, service.inBrowser, service.renewing.isEmpty())
    }

    @Test
    fun anAccountWithoutTheBackupsIsToldApart() = runBlocking {
        engine.answer("POST /api/android/connect", """{"ok":false,"error":"another account","code":"other-account"}""")
        model.renew(place, mapOf("apple_id" to "eve@example.org", "password" to "pw"))
        assertEquals(CloudStep.OtherAccount, model.state.value)
    }

    @Test
    fun aConnectionAfterARenewalIsANewPlaceAgain() = runBlocking {
        model.renew(place, mapOf("apple_id" to "anna@example.org", "password" to "pw"))
        model.reset()
        model.connect(Clouds.of("fichier")!!, mapOf("api_key" to "ab12"))
        assertFalse(engine.bodies("POST /api/android/connect").last().has("repo"))
        assertEquals(CloudStep.Done("rclone:fichier:", ""), model.state.value)
    }

    @Test
    fun aRefusedLoginGoesBackToTheForm() = runBlocking {
        engine.answer("POST /api/android/connect", """{"ok":false,"error":"wrong key"}""")
        model.connect(Clouds.of("fichier")!!, mapOf("api_key" to "x"))
        assertEquals(CloudStep.Failed, model.state.value)
        model.reset()
        assertEquals(CloudStep.Form, model.state.value)
    }
}
