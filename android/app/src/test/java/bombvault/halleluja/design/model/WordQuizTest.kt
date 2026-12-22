package bombvault.halleluja.design.model

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test
import kotlin.random.Random

class WordQuizTest {
    private val words = (1..12).map { "word${'a' + it}" }

    private fun WordQuiz.answered(change: (String) -> String = { it }) = asked.fold(this) { q, i -> q.type(i, change(words[i])) }

    @Test
    fun threeDifferentWordsAreAskedInTheirOrder() {
        repeat(50) { seed ->
            val asked = WordQuiz.of(words, Random(seed)).asked
            assertEquals(3, asked.toSet().size)
            assertEquals(asked.sorted(), asked)
            assertTrue(asked.all { it in words.indices })
        }
    }

    @Test
    fun theWordsAreRightHoweverTheyAreTyped() {
        val quiz = WordQuiz.of(words)
        assertFalse(quiz.complete)
        assertTrue(quiz.answered().right)
        assertTrue(quiz.answered { " ${it.uppercase()} " }.right)
    }

    @Test
    fun oneWrongWordIsNotEnough() {
        val quiz = WordQuiz.of(words).answered()
        val last = quiz.type(quiz.asked.last(), "other")
        assertTrue(last.complete)
        assertFalse(last.right)
    }
}
