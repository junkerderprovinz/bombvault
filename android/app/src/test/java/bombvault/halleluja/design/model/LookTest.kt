package bombvault.halleluja.design.model

import io.github.junkerderprovinz.glimstone.GlimMotion
import io.github.junkerderprovinz.glimstone.GlimShape
import io.github.junkerderprovinz.glimstone.GlimSignInScene
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class LookTest {
    @Test
    fun theLookComesBackFromTheStoreAndFromASettingsFile() {
        val look = Look(shape = GlimShape.Square, motion = GlimMotion.Wild, density = Density.Airy, lockScene = GlimSignInScene.Glass, accent = "#1D99F3", rainbow = true, palette = Look.PALETTE.reversed())
        val from = PhoneStore(MemoryValues()).also { it.look = look }
        assertEquals(look, from.look)
        val to = PhoneStore(MemoryValues())
        to.restore(from.snapshot())
        assertEquals(look, to.look)
    }

    @Test
    fun aValueTheAppDoesNotKnowFallsBackToTheStandard() {
        val store = PhoneStore(MemoryValues())
        store.restore(mapOf("look.shape" to "Triangle", "look.accent" to "red", "look.palette" to "#FFFFFF"))
        assertEquals(Look(), store.look)
    }

    @Test
    fun theLockScreenShowsTheParticlesUntilAnotherPictureIsPicked() {
        val store = PhoneStore(MemoryValues())
        assertEquals(GlimSignInScene.Grains, store.look.lockScene)
        store.look = store.look.copy(lockScene = GlimSignInScene.Paper)
        assertEquals(GlimSignInScene.Paper, store.look.lockScene)
        store.restore(mapOf("look.lockScene" to "neon"))
        assertEquals(GlimSignInScene.Grains, store.look.lockScene)
    }

    @Test
    fun eachPlaceOfAListTakesTheNextColourOfThePalette() {
        val look = Look()
        assertEquals(Look.PALETTE[0].rgb(), look.hue(0, 0f))
        assertEquals(Look.PALETTE[1].rgb(), look.hue(9, 0f))
        assertEquals(Look.PALETTE[0].rgb(), look.hue(7, 1f))
    }

    @Test
    fun betweenTwoPlacesTheColoursMix() {
        assertEquals(0x7F7F7F, Look(palette = listOf("#000000", "#FFFFFF")).hue(0, 0.5f))
    }

    @Test
    fun aColourSurvivesTheWayThroughThePicker() {
        (Look.PALETTE + Look.ACCENTS + listOf("#000000", "#FFFFFF", "#808080")).forEach { assertEquals(it, Hsv.of(it).hex) }
    }

    @Test
    fun theAccentOffersEveryColourOfTheRainbow() {
        assertEquals(Look.PALETTE.toSet(), Look.ACCENTS.toSet())
    }

    @Test
    fun onlySixHexDigitsAreAColour() {
        assertTrue(isHex("#a0B1c2"))
        assertFalse(isHex("#a0b1c"))
        assertFalse(isHex("a0b1c2"))
    }

    @Test
    fun discoIsFoundByFiveQuickSwitches() {
        val finder = DiscoFinder()
        assertFalse((0 until 4).any { finder.switchedOn(it * 1000L) })
        assertTrue(finder.switchedOn(4000))
    }

    @Test
    fun aLongBreakStartsTheCountAgain() {
        val finder = DiscoFinder()
        repeat(4) { finder.switchedOn(it * 1000L) }
        assertFalse(finder.switchedOn(9000))
    }
}
