package bombvault.halleluja.design.ui

import androidx.compose.ui.unit.dp
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class WindowPictureTest {
    @Test
    fun aPhoneHeldUprightHasRoomForThePicture() {
        assertTrue(roomForPicture(640.dp))
        assertTrue(roomForPicture(480.dp))
    }

    @Test
    fun aPhoneOnItsSideKeepsTheRoomForTheQuestion() = assertFalse(roomForPicture(412.dp))

    @Test
    fun everyPartOfAPictureArrivesFromItsOwnDepth() {
        for (picture in listOf(PhonePictures.alone, PhonePictures.server, PhonePictures.thrownAway)) {
            val parts = picture.nodes.map { it.part }
            assertEquals(picture.name, parts.distinct(), parts)
            assertFalse(picture.name, 0 in parts)
            assertEquals(picture.name, picture.nodes.map { it.layer }.sorted(), picture.nodes.map { it.layer })
        }
    }

    @Test
    fun theBackupFallsBetweenTheLidAndTheFrontOfTheBin() {
        val (lid, backup, bin) = PhonePictures.thrownAway.nodes
        assertTrue(lid.layer < backup.layer && backup.layer < bin.layer)
    }
}
