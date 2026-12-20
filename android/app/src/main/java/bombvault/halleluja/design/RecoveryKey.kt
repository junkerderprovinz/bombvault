package bombvault.halleluja.design

import bombvault.halleluja.design.model.PHRASE_WORDS
import bombvault.halleluja.design.model.phraseWords
import java.security.MessageDigest

/** What opens a phone's backups: the [hex] key of its engine, and the [secret] behind its twelve words when it has them. */
class RecoveryKey private constructor(val hex: String, val secret: ByteArray?) {
    /** The key the words of [secret] stand for. Its own label keeps it apart from a pairing group with the same words. */
    constructor(secret: ByteArray) : this(
        toHex(MessageDigest.getInstance("SHA-256").digest("bombvault/phone/app-key/v1".toByteArray() + secret)),
        secret,
    )

    companion object {
        private val HEX = Regex("[0-9a-f]{64}")

        /** Reads twelve words, or the 64 characters a desktop shows. Anything else fails with [Phrase.Refused]. */
        fun read(typed: String, phrase: Phrase): Result<RecoveryKey> {
            val blocks = typed.lowercase().split(Regex("\\s+")).filter { it.isNotEmpty() }
            val joined = blocks.joinToString("")
            if (blocks.size != PHRASE_WORDS && HEX.matches(joined)) return Result.success(RecoveryKey(joined, null))
            return phrase.decode(phraseWords(typed).joinToString(" ")).map(::RecoveryKey)
        }
    }
}
