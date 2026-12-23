package bombvault.halleluja.design.model

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class PhraseFieldsTest {
    private val twelve = (1..12).map { "word${'a' + it}" }

    @Test
    fun aPastedPhraseFillsEveryField() {
        val fields = PhraseFields().put(0, twelve.joinToString(" "))
        assertEquals(twelve, fields.words)
        assertTrue(fields.complete)
    }

    @Test
    fun listNumbersCommasAndLineBreaksFallAway() {
        assertEquals(listOf("apple", "pear", "plum"), phraseWords("1. Apple,\n2) pear; 3 PLUM"))
    }

    @Test
    fun aPasteInTheMiddleFillsTheFieldsAfterIt() {
        val fields = PhraseFields().put(10, "one two")
        assertEquals(listOf("one", "two"), fields.words.drop(10))
        assertFalse(fields.complete)
        assertNull(fields.tooMany)
    }

    @Test
    fun aPasteThatDoesNotFitSaysHowManyWordsItHeld() {
        assertEquals(13, PhraseFields().put(0, (twelve + "more").joinToString(" ")).tooMany)
    }

    @Test
    fun anEmptiedFieldIsEmptyAgain() {
        assertEquals(0, PhraseFields().put(0, "one").put(0, "").filled)
    }

    @Test
    fun fastTypingIsNeverReplacedByWhatWasTypedBefore() {
        val typing = PhraseTyping(PhraseFields())
        for (text in listOf("h", "hu", "hun", "hund")) assertEquals(emptyList<Int>(), typing.type(0, text))
        assertEquals("hund", typing.fields.words[0])
        assertEquals(emptyList<Int>(), typing.show(typing.fields))
    }

    @Test
    fun aWordTypedRightAfterAnotherKeepsBoth() {
        val typing = PhraseTyping(PhraseFields())
        typing.type(0, "hund")
        typing.type(1, "k")
        assertEquals(listOf("hund", "k"), typing.fields.words.take(2))
    }

    @Test
    fun aPasteRewritesTheFieldsItFills() {
        val typing = PhraseTyping(PhraseFields())
        assertEquals(listOf(10, 11), typing.type(10, "one two three"))
        assertEquals(3, typing.fields.tooMany)
        assertEquals(emptyList<Int>(), typing.type(10, "one"))
        assertEquals(3, typing.fields.tooMany)
    }

    @Test
    fun wordsFromElsewhereShowInTheFieldsTheyChange() {
        val typing = PhraseTyping(PhraseFields())
        typing.type(0, "word")
        assertEquals(listOf(1), typing.show(typing.fields.put(1, "more")))
        assertEquals("more", typing.fields.words[1])
    }

    @Test
    fun aDesktopKeyIsKnownInBlocksAndInOnePiece() {
        val hex = "0123456789abcdef".repeat(4)
        assertTrue(isDesktopKey(hex))
        assertTrue(isDesktopKey(hex.uppercase().chunked(8).joinToString("\n")))
        assertFalse(isDesktopKey(hex.dropLast(1)))
        assertFalse(isDesktopKey("abandon ability able"))
    }
}
