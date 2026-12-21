package bombvault.halleluja.design.ui

import android.os.Build
import androidx.compose.foundation.gestures.awaitEachGesture
import androidx.compose.foundation.gestures.awaitFirstDown
import androidx.compose.foundation.gestures.waitForUpOrCancellation
import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.foundation.layout.Box
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.compositionLocalOf
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.runtime.withFrameMillis
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.res.colorResource
import bombvault.halleluja.design.model.Look
import bombvault.halleluja.design.model.Theme
import bombvault.halleluja.design.model.rgb
import io.github.junkerderprovinz.glimstone.GlimButton
import io.github.junkerderprovinz.glimstone.GlimButtonSize
import io.github.junkerderprovinz.glimstone.GlimColors
import io.github.junkerderprovinz.glimstone.GlimConfirmButton
import io.github.junkerderprovinz.glimstone.GlimConfirmVerb
import io.github.junkerderprovinz.glimstone.GlimGlyphData
import io.github.junkerderprovinz.glimstone.GlimLabelMode
import io.github.junkerderprovinz.glimstone.GlimMotion
import io.github.junkerderprovinz.glimstone.GlimStoneTheme
import io.github.junkerderprovinz.glimstone.GlimTheme
import io.github.junkerderprovinz.glimstone.GlimTone
import io.github.junkerderprovinz.glimstone.LocalGlimColors
import io.github.junkerderprovinz.glimstone.withAccent
import kotlinx.coroutines.delay
import kotlin.math.floor
import kotlin.random.Random

/** The look in force, for the choices the theme itself does not carry. */
val LocalLook = compositionLocalOf { Look() }

private class Hues(val seed: Int) {
    var shift by mutableFloatStateOf(0f)
}

private val LocalHues = compositionLocalOf { Hues(0) }

/** Counts the coloured rows of a page, so each takes the next colour. */
class HueOrder {
    private var next = 0
    fun take(): Int = next++
}

val LocalHueOrder = compositionLocalOf { HueOrder() }

private const val HUE_MS = 2400f
private const val HUE_FRAME_MS = 80L

fun colourOf(hex: String): Color = Color(hex.rgb() or (0xFF shl 24))

/** Whether the phone hands apps a colour of its own. */
val systemAccent: Boolean get() = Build.VERSION.SDK_INT >= Build.VERSION_CODES.S

@Composable
fun accentOf(look: Look): Color = when {
    look.accent.isNotEmpty() -> colourOf(look.accent)
    Build.VERSION.SDK_INT >= Build.VERSION_CODES.S -> colorResource(android.R.color.system_accent1_500)
    else -> colourOf(Look.ACCENTS.first())
}

@Composable
fun Theme.isDark(): Boolean = when (this) {
    Theme.Light -> false
    Theme.Dark -> true
    Theme.System -> isSystemInDarkTheme()
}

/** GlimStone in the [look] the person chose, with the rainbow's colours ready for [Hued]. */
@Composable
fun LookTheme(look: Look, dark: Boolean, oled: Boolean, content: @Composable () -> Unit) {
    val turned = remember { Random.nextInt(Look.PALETTE.size) }
    val hues = remember(look.rotate) { Hues(if (look.rotate) turned else 0) }
    if (look.rainbow && look.disco) {
        LaunchedEffect(hues, look.motion) {
            val start = withFrameMillis { it }
            while (true) {
                val at = (withFrameMillis { it } - start) / HUE_MS
                hues.shift = if (look.motion == GlimMotion.Off) floor(at) else at
                delay(HUE_FRAME_MS)
            }
        }
    }
    GlimStoneTheme(
        dark = dark,
        shape = look.shape,
        oled = oled,
        accent = accentOf(look),
        tone = look.tone.takeIf { it.isNotEmpty() }?.let(::colourOf),
        toneStrength = look.toneStrength,
        light = look.light,
        glyphs = look.glyphs,
        layout = look.layout,
        motion = look.motion,
    ) {
        CompositionLocalProvider(LocalLook provides look, LocalHues provides hues, content = content)
    }
}

// Only the accent moves. A picked accent would tint the stone too, and every row would stand on a ground of its own.
private fun GlimColors.hued(hue: Color): GlimColors = withAccent(hue).let {
    copy(accent = it.accent, accentContrast = it.accentContrast, accentSoft = it.accentSoft)
}

private fun GlimColors.resting(): GlimColors = copy(accent = stoneTextSub, accentContrast = stoneSurface, accentSoft = stoneSurface2)

/**
 * Gives [content] the next colour of the rainbow as its accent while the rainbow is on. In the
 * reactive mode the colour shows only while [active] or under a finger.
 */
@Composable
fun Hued(modifier: Modifier = Modifier, active: Boolean = false, content: @Composable () -> Unit) {
    val look = LocalLook.current
    val order = LocalHueOrder.current
    val place = remember(order) { order.take() }
    if (!look.rainbow) {
        Box(modifier, propagateMinConstraints = true) { content() }
        return
    }
    val hues = LocalHues.current
    val base = GlimTheme.colors
    var pressed by remember { mutableStateOf(false) }
    val press = if (!look.reactive) Modifier else Modifier.pointerInput(Unit) {
        awaitEachGesture {
            awaitFirstDown(requireUnconsumed = false)
            pressed = true
            waitForUpOrCancellation()
            pressed = false
        }
    }
    val colors = if (look.reactive && !active && !pressed) base.resting() else base.hued(Color(look.hue(place, hues.seed + hues.shift) or (0xFF shl 24)))
    CompositionLocalProvider(LocalGlimColors provides colors) {
        Box(modifier.then(press), propagateMinConstraints = true) { content() }
    }
}

/** A button in the label mode of the look. [key] is the taller size for the button a page or window is there for. */
@Composable
fun Btn(
    label: String,
    glyph: GlimGlyphData,
    onClick: (() -> Unit)?,
    modifier: Modifier = Modifier,
    main: Boolean = false,
    key: Boolean = false,
    busy: Boolean = false,
) = GlimButton(
    label,
    onClick,
    modifier,
    glyph,
    tone = if (main) GlimTone.Accent else GlimTone.Neutral,
    mode = LocalLook.current.buttons,
    busy = busy,
    size = if (key) GlimButtonSize.Key else GlimButtonSize.Normal,
)

/** A button that shows its glyph alone and reads its [label] out. */
@Composable
fun IconBtn(label: String, glyph: GlimGlyphData, onClick: (() -> Unit)?, modifier: Modifier = Modifier) =
    GlimButton(label, onClick, modifier, glyph, mode = GlimLabelMode.Glyph)

/** A button that asks [question] before it does what cannot be undone. A [lone] glyph spells out only the question. */
@Composable
fun AskBtn(
    label: String,
    glyph: GlimGlyphData,
    question: String,
    onConfirm: () -> Unit,
    modifier: Modifier = Modifier,
    lone: Boolean = false,
) = GlimConfirmButton(label, onConfirm, modifier, glyph, GlimConfirmVerb.Remove, question, if (lone) GlimLabelMode.Glyph else LocalLook.current.buttons)
