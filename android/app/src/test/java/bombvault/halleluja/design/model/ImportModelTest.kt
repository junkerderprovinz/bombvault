package bombvault.halleluja.design.model

import bombvault.halleluja.design.GroupInfo
import bombvault.halleluja.design.Phrase
import bombvault.halleluja.design.PhraseError
import bombvault.halleluja.design.Server
import bombvault.halleluja.design.SettingsBackup
import bombvault.halleluja.design.SettingsFile
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class ImportModelTest {
    private val backup = SettingsBackup(
        servers = listOf(Server("a", "Tower", "https://tower.lan:3443/", "AB"), Server("b", "Office", "https://office.lan/", "CD")),
        memberKeys = emptyMap(),
        phone = mapOf("oled" to true),
        group = GroupInfo("id", "My phone", "wss://relay.example/ws"),
        launcher = mapOf("theme" to "Dark", "sched.on" to "true"),
    )
    private val applied = mutableListOf<Pair<SettingsBackup, Map<String, String>>>()
    private val model = ImportModel(
        secretOf = { if (it == "right") Result.success("from words") else Result.failure(Phrase.Refused(PhraseError.Checksum)) },
        apply = { b, s -> applied += b to s },
    )

    private fun file(password: String? = null, credentials: Boolean = true, backup: SettingsBackup = this.backup) =
        SettingsFile.build(backup, mapOf("secret" to "s"), password?.toCharArray(), credentials, SettingsFile.Origin(500, "1.2.0"))

    @Test
    fun aLockedFileShowsWhatItHoldsBeforeItGoesIn() = runBlocking {
        model.open(file("pw"), "my-settings.json")
        assertEquals(ImportStep.Password(wrong = false), model.state.value)
        model.unlock("other")
        assertEquals(ImportStep.Password(wrong = true), model.state.value)
        model.unlock("pw")
        assertEquals(
            ImportStep.Preview("my-settings.json", 500, "1.2.0", servers = 2, withCredentials = true, areas = listOf(SettingsArea.Servers, SettingsArea.Look, SettingsArea.Phone)),
            model.state.value,
        )
        assertTrue(applied.isEmpty())
        model.confirm()
        assertEquals(listOf(backup to mapOf("secret" to "s")), applied)
        assertEquals(ImportStep.Done, model.state.value)
    }

    @Test
    fun aFileWithoutCredentialsAsksForTheWordsFirst() = runBlocking {
        model.open(file("pw", credentials = false))
        model.unlock("pw")
        assertEquals(ImportStep.Words(null), model.state.value)
        model.words("wrong")
        assertEquals(ImportStep.Words(PhraseError.Checksum), model.state.value)
        model.words("right")
        assertEquals(false, (model.state.value as ImportStep.Preview).withCredentials)
        model.confirm()
        assertEquals(mapOf("secret" to "from words"), applied.single().second)
    }

    @Test
    fun aPhoneThatWasNeverPairedGoesStraightToThePreview() = runBlocking {
        model.open(file(backup = SettingsBackup(emptyList(), emptyMap(), emptyMap(), null, mapOf("look.tone" to "soft"))))
        assertEquals(listOf(SettingsArea.Look), (model.state.value as ImportStep.Preview).areas)
    }

    @Test
    fun aFileThatCannotBeReadSaysWhy() = runBlocking {
        model.open("{}")
        assertEquals(ImportStep.Refused(SettingsFile.Why.Kind), model.state.value)
        model.open(null)
        assertEquals(ImportStep.Refused(SettingsFile.Why.Broken), model.state.value)
        model.open("""{"kind":"bombvault-settings","version":9}""")
        assertEquals(ImportStep.Refused(SettingsFile.Why.Version), model.state.value)
    }

    @Test
    fun cancellingLetsGoOfTheFile() = runBlocking {
        model.open(file())
        model.cancel()
        model.confirm()
        assertEquals(ImportStep.None, model.state.value)
        assertTrue(applied.isEmpty())
    }
}
