package bombvault.halleluja.design

import org.junit.Assert.assertArrayEquals
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertThrows
import org.junit.Rule
import org.junit.Test
import org.junit.rules.TemporaryFolder
import java.io.ByteArrayInputStream
import java.io.File
import java.io.IOException
import java.io.InputStream
import java.io.SequenceInputStream
import kotlin.random.Random

class AttachmentsTest {
    @get:Rule
    val tmp = TemporaryFolder()

    private val folder by lazy { File(tmp.root, "mms") }

    @Test
    fun anAttachmentIsKeptAsItIs() {
        val picture = Random(1).nextBytes(300_000)
        val name = keepAttachment(ByteArrayInputStream(picture), folder)!!
        assertArrayEquals(picture, File(folder, name).readBytes())
    }

    @Test
    fun aPictureSentTwiceIsKeptOnceAndUnderTheSameNameEveryTime() {
        val names = List(2) { keepAttachment(ByteArrayInputStream("cat".toByteArray()), folder) }
        assertEquals("77af778b51abd4a3c51c5ddd97204a9c3ae614ebccb75a606c3b6865aed6744e", names.distinct().single())
        assertEquals(names.toSet(), folder.list()!!.toSet())
    }

    @Test
    fun otherAttachmentsGetOtherNames() {
        val (cat, dog) = listOf("cat", "dog").map { keepAttachment(ByteArrayInputStream(it.toByteArray()), folder) }
        assertNotEquals(cat, dog)
        assertEquals(2, folder.list()!!.size)
    }

    @Test
    fun anAttachmentThatBreaksOffLeavesNothingBehind() {
        val broken = object : InputStream() {
            override fun read(): Int = throw IOException("I/O error")
        }
        assertNull(keepAttachment(SequenceInputStream(ByteArrayInputStream(ByteArray(100_000)), broken), folder))
        assertEquals(0, folder.list()!!.size)
    }

    @Test
    fun attachmentsThatDoNotFitNameWhatIsMissing() {
        val full = assertThrows(PhoneFull::class.java) { checkRoom(needed = 3_000, free = RESERVE + 1_000) }
        assertEquals(2_000, full.missing)
    }

    @Test
    fun attachmentsThatFitAndMessagesWithoutAnyNeedNothingMore() {
        checkRoom(needed = 3_000, free = RESERVE + 3_000)
        checkRoom(needed = 0, free = 0)
    }
}
