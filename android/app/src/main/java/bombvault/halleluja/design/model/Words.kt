package bombvault.halleluja.design.model

const val PHRASE_WORDS = 12

/** The words of a pasted phrase, without line breaks, commas and the numbers of a list. */
fun phraseWords(text: String): List<String> =
    text.split(Regex("[\\s,;]+")).map { it.replace(Regex("^\\d+[.):]*$"), "").lowercase() }.filter { it.isNotEmpty() }

private val DESKTOP_KEY = Regex("[0-9a-f]{64}")

/** Whether [text] is the key a desktop shows in place of twelve words, in blocks or in one piece. */
fun isDesktopKey(text: String): Boolean = DESKTOP_KEY.matches(text.filterNot { it.isWhitespace() }.lowercase())

/** The twelve fields of a phrase. [tooMany] is how many words a paste held when they did not fit. */
data class PhraseFields(val words: List<String> = List(PHRASE_WORDS) { "" }, val tooMany: Int? = null) {
    val filled: Int get() = words.count { it.isNotEmpty() }
    val complete: Boolean get() = filled == PHRASE_WORDS
    val phrase: String get() = words.joinToString(" ")

    /** Puts the words of [text] into the fields from [from] on. */
    fun put(from: Int, text: String): PhraseFields {
        val typed = phraseWords(text)
        val room = PHRASE_WORDS - from
        val next = words.toMutableList()
        if (typed.isEmpty()) next[from] = "" else typed.take(room).forEachIndexed { i, w -> next[from + i] = w }
        return PhraseFields(next, typed.size.takeIf { it > room })
    }
}

/** Tells the words typed into the fields from the ones that come from elsewhere, since writing a typed one back would undo the letters after it. */
class PhraseTyping(start: PhraseFields) {
    var fields = start
        private set

    /** Takes the [text] that field [from] holds and returns the fields that have to show another one, as after a paste. */
    fun type(from: Int, text: String): List<Int> {
        val typed = phraseWords(text)
        if (typed.size > 1 || typed.firstOrNull().orEmpty() != fields.words[from]) fields = fields.put(from, text)
        return if (typed.size > 1) (from until minOf(from + typed.size, PHRASE_WORDS)).toList() else emptyList()
    }

    /** Takes [next] and returns the fields whose word was not typed there. */
    fun show(next: PhraseFields): List<Int> {
        val before = fields.words
        fields = next
        return next.words.indices.filter { next.words[it] != before[it] }
    }
}
