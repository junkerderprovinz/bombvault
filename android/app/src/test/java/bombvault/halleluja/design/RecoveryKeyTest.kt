package bombvault.halleluja.design

import bombvault.halleluja.design.engine.EngineApi
import bombvault.halleluja.design.model.FakeEngine
import bombvault.halleluja.design.model.RecoveryModel
import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import java.io.File

// A change of the expected keys locks every phone out of its backups.
class RecoveryKeyTest {
    private val phrase = Phrase(File("src/main/assets/bip39-english.txt").readLines().filter { it.isNotBlank() })
    private val vectors = mapOf(
        "legal winner thank year wave sausage worth useful legal winner thank yellow" to
            "e1e16940f363d1c20084a3c9bd2efe4af26f4929066cebc850789af3c730994a",
        "abandon amount liar amount expire adjust cage candy arch gather drum buyer" to
            "4565913867717ddbecda63b50daf971216a0108b88d9999e9289c36a242a1932",
    )
    private val words = vectors.keys.first()

    private fun refused(typed: String) = (RecoveryKey.read(typed, phrase).exceptionOrNull() as Phrase.Refused).reason

    @Test
    fun theWordsGiveTheSameKeyOnEveryPhone() {
        for ((words, key) in vectors) {
            val read = RecoveryKey.read(words, phrase).getOrThrow()
            assertEquals(key, read.hex)
            assertEquals(words, phrase.encode(read.secret!!).joinToString(" "))
        }
    }

    @Test
    fun everySecretComesBackFromItsWords() {
        repeat(200) {
            val secret = newSecret()
            assertArrayEquals(secret, phrase.decode(phrase.encode(secret).joinToString(" ")).getOrThrow())
        }
    }

    @Test
    fun theKeyIsNotTheOneOfAGroupWithTheSameWords() {
        val secret = phrase.decode(words).getOrThrow()
        val group = GroupKeys(secret)
        assertNotEquals(group.relayKey, RecoveryKey(secret).hex)
        assertNotEquals(toHex(group.frameKey), RecoveryKey(secret).hex)
    }

    @Test
    fun wordsAreReadAsTheyStandOnPaper() {
        val list = words.split(" ").mapIndexed { i, w -> "${i + 1}. ${w.replaceFirstChar(Char::uppercase)}" }.joinToString("\n")
        assertEquals(vectors[words], RecoveryKey.read(list, phrase).getOrThrow().hex)
    }

    @Test
    fun aWrongWordIsRefusedWithItsReason() {
        assertEquals(PhraseError.Checksum, refused(words.replace("yellow", "year")))
        assertEquals(PhraseError.UnknownWord("yelow", 12), refused(words.replace("yellow", "yelow")))
        assertEquals(PhraseError.WordCount(11), refused(words.substringBeforeLast(" ")))
    }

    @Test
    fun theKeyOfADesktopIsReadInBlocksAndCapitals() {
        val key = "ab12".repeat(16)
        val read = RecoveryKey.read("\n" + key.uppercase().chunked(8).joinToString(" ") + " ", phrase).getOrThrow()
        assertEquals(key, read.hex)
        assertNull(read.secret)
        assertTrue(refused(key.dropLast(1)) is PhraseError.WordCount)
    }

    @Test
    fun onlyWordsThatOpenTheBackupsAreShown() = runBlocking {
        val secret = phrase.decode(words).getOrThrow()
        val own = """{"ok":true,"key":"${vectors[words]}"}"""
        val engine = FakeEngine("GET /api/backup-key" to own)
        val m = RecoveryModel(EngineApi(engine), phrase) { listOf(newSecret(), secret) }
        m.refresh()
        assertEquals(words.split(" "), m.state.value.words)

        val desktop = "ab12".repeat(16)
        engine.answer("GET /api/backup-key", """{"ok":true,"key":"$desktop"}""")
        m.refresh()
        assertEquals(emptyList<String>(), m.state.value.words)
        assertEquals(desktop, m.state.value.hex)

        engine.answer("GET /api/backup-key", """{"ok":false,"error":"locked"}""")
        m.refresh()
        assertTrue(m.state.value.failed)
    }
}
