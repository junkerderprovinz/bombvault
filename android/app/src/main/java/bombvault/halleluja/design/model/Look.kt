package bombvault.halleluja.design.model

import io.github.junkerderprovinz.glimstone.GlimGlyphStyle
import io.github.junkerderprovinz.glimstone.GlimLabelMode
import io.github.junkerderprovinz.glimstone.GlimLayout
import io.github.junkerderprovinz.glimstone.GlimLight
import io.github.junkerderprovinz.glimstone.GlimMotion
import io.github.junkerderprovinz.glimstone.GlimShape
import io.github.junkerderprovinz.glimstone.GlimSignInScene
import io.github.junkerderprovinz.glimstone.GlimToneStrength

/** How high the rows of a list stand, in dp. */
enum class Density(val row: Int) { Compact(44), Normal(56), Airy(68) }

/** The look the person chose. An empty [accent] takes the phone's own colour, an empty [tone] follows the accent. */
data class Look(
    val toneStrength: GlimToneStrength = GlimToneStrength.Default,
    val shape: GlimShape = GlimShape.Soft,
    val motion: GlimMotion = GlimMotion.Default,
    val light: GlimLight = GlimLight.Default,
    val glyphs: GlimGlyphStyle = GlimGlyphStyle.Default,
    val layout: GlimLayout = GlimLayout.Default,
    val density: Density = Density.Normal,
    val lockScene: GlimSignInScene = GlimSignInScene.Default,
    val buttons: GlimLabelMode = GlimLabelMode.TextGlyph,
    val tabs: GlimLabelMode = GlimLabelMode.TextGlyph,
    val accent: String = ACCENTS.first(),
    val tone: String = "",
    val rainbow: Boolean = false,
    val disco: Boolean = false,
    val reactive: Boolean = false,
    val rotate: Boolean = false,
    val palette: List<String> = PALETTE,
) {
    /** The colour a list item at [index] takes, moved along the palette by [shift] places. */
    fun hue(index: Int, shift: Float): Int {
        val at = (index + shift).mod(palette.size.toFloat())
        val from = palette[at.toInt() % palette.size].rgb()
        val to = palette[(at.toInt() + 1) % palette.size].rgb()
        val part = at - at.toInt()
        return listOf(16, 8, 0).fold(0) { c, s ->
            val a = from shr s and 0xFF
            c or ((a + ((to shr s and 0xFF) - a) * part).toInt() shl s)
        }
    }

    companion object {
        val ACCENTS = listOf("#FCC419", "#1D99F3", "#6FDC8C", "#FF8389", "#BE95FF", "#FF832B", "#3DDBD9", "#FF7EB6")
        val PALETTE = listOf("#FF8389", "#FF832B", "#FCC419", "#6FDC8C", "#3DDBD9", "#1D99F3", "#BE95FF", "#FF7EB6")
    }
}

private val HEX = Regex("#[0-9A-Fa-f]{6}")

fun isHex(text: String): Boolean = HEX.matches(text)

/** The red, green and blue of a hex colour in one number. */
fun String.rgb(): Int = drop(1).toInt(16)

/** Hue in degrees, saturation and value from 0 to 1, as the colour picker moves them. */
data class Hsv(val hue: Float, val saturation: Float, val value: Float) {
    val hex: String get() {
        val c = value * saturation
        val x = c * (1 - kotlin.math.abs(hue / 60f % 2 - 1))
        val (r, g, b) = when ((hue / 60f).toInt()) {
            0 -> Triple(c, x, 0f)
            1 -> Triple(x, c, 0f)
            2 -> Triple(0f, c, x)
            3 -> Triple(0f, x, c)
            4 -> Triple(x, 0f, c)
            else -> Triple(c, 0f, x)
        }
        return "#" + listOf(r, g, b).joinToString("") { "%02X".format(Math.round((it + value - c) * 255)) }
    }

    companion object {
        fun of(hex: String): Hsv {
            val rgb = hex.rgb()
            val (r, g, b) = listOf(16, 8, 0).map { (rgb shr it and 0xFF) / 255f }
            val max = maxOf(r, g, b)
            val d = max - minOf(r, g, b)
            val hue = when {
                d == 0f -> 0f
                max == r -> 60 * ((g - b) / d).mod(6f)
                max == g -> 60 * ((b - r) / d + 2)
                else -> 60 * ((r - g) / d + 4)
            }
            return Hsv(hue, if (max == 0f) 0f else d / max, max)
        }
    }
}

/** Finds the hidden disco mode: five times on, each within three seconds of the last. */
class DiscoFinder {
    private var taps = 0
    private var last = 0L

    fun switchedOn(at: Long): Boolean {
        taps = if (taps > 0 && at - last <= GAP_MS) taps + 1 else 1
        last = at
        return taps >= TAPS
    }

    private companion object {
        const val TAPS = 5
        const val GAP_MS = 3000L
    }
}
