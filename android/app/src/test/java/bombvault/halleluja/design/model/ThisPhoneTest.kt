package bombvault.halleluja.design.model

import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class ThisPhoneTest {
    private val phone = ThisPhone(34, listOf("arm64-v8a"))

    @Test
    fun anAppThatNeedsANewerAndroidDoesNotRun() {
        assertFalse(phone.runs(35, emptyList()))
        assertTrue(phone.runs(34, emptyList()))
    }

    @Test
    fun anAppWithoutCodeForTheProcessorDoesNotRun() {
        assertFalse(phone.runs(29, listOf("armeabi-v7a", "x86_64")))
        assertTrue(phone.runs(29, listOf("armeabi-v7a", "arm64-v8a")))
    }

    @Test
    fun anAppWhoseNeedsAreUnknownIsTakenToRun() = assertTrue(phone.runs(0, emptyList()))
}
