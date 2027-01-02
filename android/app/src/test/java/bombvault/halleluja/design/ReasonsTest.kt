package bombvault.halleluja.design

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

class ReasonsTest {
    @Test
    fun theAppHasWordsForTheFrequentReasons() {
        val words = mapOf(
            "network-failed" to R.string.why_unreachable,
            "signed-out" to R.string.why_sign_in,
            "disk-full" to R.string.why_full,
            "nearly-full" to R.string.why_full,
            "permission-denied" to R.string.why_denied,
            "set-path-missing" to R.string.why_folder,
            "wrong-password" to R.string.why_key,
            "no-root" to R.string.why_root,
            "card-missing" to R.string.ui_need_card,
            "run-going" to R.string.ui_busy,
            "interrupted" to R.string.why_interrupted,
            "snapshot-damaged" to R.string.notice_damaged,
            "repo-damaged" to R.string.notice_damaged,
            "attachments-missing" to R.string.why_attachments,
            "phone-full" to R.string.why_phone_full,
        )
        assertEquals(words, words.mapValues { reasonText(it.key) })
    }

    @Test
    fun anotherReasonKeepsTheWordsOfTheEngine() {
        assertNull(reasonText(""))
        assertNull(reasonText("tar-failed"))
    }
}
