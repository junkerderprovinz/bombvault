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
    fun aDesktopKeyIsKnownInBlocksAndInOnePiece() {
        val hex = "0123456789abcdef".repeat(4)
        assertTrue(isDesktopKey(hex))
        assertTrue(isDesktopKey(hex.uppercase().chunked(8).joinToString("\n")))
        assertFalse(isDesktopKey(hex.dropLast(1)))
        assertFalse(isDesktopKey("abandon ability able"))
    }
}
