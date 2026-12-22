package bombvault.halleluja.design.ui

import androidx.compose.ui.graphics.luminance
import io.github.junkerderprovinz.glimstone.GlimColors
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class PicturesTest {
    @Test
    fun picturesStandOffTheirTileOnTheLightRamp() {
        val light = GlimColors.Light
        val drawn = light.forPictures()
        assertTrue(drawn.stoneSurface3.luminance() < light.stoneSurface2.luminance() * 0.7f)
        assertTrue(drawn.stoneGround.luminance() < light.stoneSurface2.luminance())
        assertTrue(drawn.stoneSurface3.luminance() < drawn.stoneGround.luminance())
        assertEquals(light.accent, drawn.accent)
    }

    @Test
    fun theDarkRampKeepsItsStone() = assertEquals(GlimColors.Dark, GlimColors.Dark.forPictures())
}
