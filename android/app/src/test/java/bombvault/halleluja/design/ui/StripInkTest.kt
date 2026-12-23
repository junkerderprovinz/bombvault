package bombvault.halleluja.design.ui

import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.luminance
import bombvault.halleluja.design.model.Look
import io.github.junkerderprovinz.glimstone.GlimColors
import io.github.junkerderprovinz.glimstone.withAccent
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

/** The logo of an instance is drawn in the ink of the accent its strip is filled with. */
class StripInkTest {
    private fun inkOn(strip: String): Color = GlimColors.Light.withAccent(colourOf(strip)).accentContrast

    @Test
    fun theLogoIsBlackOnEveryColourTheAppOffers() {
        (Look.ACCENTS + Look.PALETTE).forEach { assertTrue(it, inkOn(it).luminance() < 0.01f) }
    }

    @Test
    fun theLogoIsWhiteOnADarkColourOfOnesOwn() {
        assertEquals(Color.White, inkOn("#1F3A8A"))
    }
}
