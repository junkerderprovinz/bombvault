package bombvault.halleluja.design.model

import kotlin.random.Random

/** Asks for three of the twelve [words] by their place, to see that they really stand on paper. */
data class WordQuiz(private val words: List<String>, val asked: List<Int>, val typed: Map<Int, String> = emptyMap()) {
    val complete: Boolean get() = asked.all { !typed[it].isNullOrEmpty() }
    val right: Boolean get() = asked.all { typed[it] == words[it] }

    fun type(place: Int, word: String): WordQuiz = copy(typed = typed + (place to word.trim().lowercase()))

    companion object {
        fun of(words: List<String>, random: Random = Random): WordQuiz = WordQuiz(words, words.indices.shuffled(random).take(3).sorted())
    }
}
