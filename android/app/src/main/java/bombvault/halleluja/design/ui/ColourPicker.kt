package bombvault.halleluja.design.ui

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.gestures.awaitEachGesture
import androidx.compose.foundation.gestures.awaitFirstDown
import androidx.compose.foundation.gestures.drag
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.input.InputTransformation
import androidx.compose.foundation.text.input.maxLength
import androidx.compose.foundation.text.input.rememberTextFieldState
import androidx.compose.foundation.text.input.setTextAndPlaceCursorAtEnd
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.setValue
import androidx.compose.runtime.snapshotFlow
import androidx.compose.ui.Alignment
import androidx.compose.ui.BiasAlignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.shadow
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.layout.Layout
import androidx.compose.ui.platform.LocalLayoutDirection
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.ProgressBarRangeInfo
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.progressBarRangeInfo
import androidx.compose.ui.semantics.selected
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.setProgress
import androidx.compose.ui.unit.Constraints
import androidx.compose.ui.unit.LayoutDirection
import androidx.compose.ui.unit.dp
import bombvault.halleluja.design.R
import bombvault.halleluja.design.model.Hsv
import bombvault.halleluja.design.model.isHex
import io.github.junkerderprovinz.glimstone.GlimMetrics
import io.github.junkerderprovinz.glimstone.GlimTextField
import io.github.junkerderprovinz.glimstone.GlimTheme
import io.github.junkerderprovinz.glimstone.glimOutline
import kotlinx.coroutines.flow.drop

private val DISC = 32.dp
private const val HUE_MAX = 359f
private val Wheel = listOf(Color.Red, Color.Yellow, Color.Green, Color.Cyan, Color.Blue, Color.Magenta, Color.Red)

/** One colour of a [DiscRow]. */
@Composable
fun Disc(name: String, on: Boolean, fill: Brush, onClick: (() -> Unit)?, content: @Composable () -> Unit = {}) {
    val c = GlimTheme.colors
    Box(
        Modifier
            .border(2.dp, if (on) c.stoneText else c.stoneBorder, glimOutline(c.shape.pill))
            .alpha(if (onClick != null) 1f else 0.45f)
            .clickable(remember { MutableInteractionSource() }, indication = null, enabled = onClick != null, role = Role.RadioButton) { onClick?.invoke() }
            .semantics {
                contentDescription = name
                selected = on
            }
            .padding(4.dp)
            .clip(glimOutline(c.shape.pill))
            .background(fill),
        contentAlignment = Alignment.Center,
    ) { content() }
}

/** A disc that opens the picker for [hex] and hands on every colour it passes through. */
@Composable
fun PickerDisc(name: String, on: Boolean, fill: Brush, hex: String, onPick: (String) -> Unit) {
    var open by remember { mutableStateOf(false) }
    Disc(name, on, fill, { open = true }) { if (open) Float({ open = false }) { ColourPicker(hex, onPick) } }
}

/** A field of saturation and brightness over a band of hues, with the colour's number under them. */
@Composable
private fun ColourPicker(start: String, onPick: (String) -> Unit) {
    var colour by remember { mutableStateOf(Hsv.of(start)) }
    val number = rememberTextFieldState(start)
    val pick by rememberUpdatedState(onPick)
    val move: (Hsv) -> Unit = {
        colour = it
        number.setTextAndPlaceCursorAtEnd(it.hex)
        pick(it.hex)
    }
    LaunchedEffect(number) {
        snapshotFlow { "#" + number.text.toString().removePrefix("#").uppercase() }.drop(1).collect { typed ->
            if (isHex(typed) && typed != colour.hex) {
                colour = Hsv.of(typed)
                pick(typed)
            }
        }
    }
    val control = glimOutline(GlimTheme.colors.shape.control)
    Column(Modifier.width(244.dp).padding(GlimMetrics.space6), verticalArrangement = Arrangement.spacedBy(GlimMetrics.space4)) {
        val field = stringResource(R.string.ui_pick_shade)
        Box(
            Modifier
                .fillMaxWidth()
                .height(112.dp)
                .clip(control)
                .background(Color.hsv(colour.hue, 1f, 1f))
                .background(Brush.horizontalGradient(listOf(Color.White, Color.Transparent)))
                .background(Brush.verticalGradient(listOf(Color.Transparent, Color.Black)))
                .dragged { move(colour.copy(saturation = it.x, value = 1 - it.y)) }
                .semantics { contentDescription = field },
        ) {
            Box(
                Modifier
                    .align(across(colour.saturation, 1 - colour.value))
                    .size(12.dp)
                    .shadow(2.dp, CircleShape)
                    .border(2.dp, Color.White, CircleShape),
            )
        }
        val hue = stringResource(R.string.ui_pick_hue)
        Box(
            Modifier
                .fillMaxWidth()
                .height(18.dp)
                .dragged { move(colour.copy(hue = it.x * HUE_MAX)) }
                .semantics {
                    contentDescription = hue
                    progressBarRangeInfo = ProgressBarRangeInfo(colour.hue, 0f..HUE_MAX)
                    setProgress {
                        move(colour.copy(hue = it.coerceIn(0f, HUE_MAX)))
                        true
                    }
                },
        ) {
            Box(Modifier.align(Alignment.Center).fillMaxWidth().height(14.dp).clip(glimOutline(GlimTheme.colors.shape.pill)).background(Brush.horizontalGradient(Wheel)))
            Box(Modifier.align(across(colour.hue / HUE_MAX, 0.5f)).size(8.dp, 18.dp).shadow(2.dp, RoundedCornerShape(3.dp)).background(Color.White, RoundedCornerShape(3.dp)))
        }
        GlimTextField(number, stringResource(R.string.ui_pick_hex), Modifier.fillMaxWidth(), mono = true, inputTransformation = InputTransformation.maxLength(7))
    }
}

// Both bands run from left to right in every language, so their marks do too.
@Composable
private fun across(x: Float, y: Float): Alignment {
    val side = if (LocalLayoutDirection.current == LayoutDirection.Ltr) 1 else -1
    return BiasAlignment((x * 2 - 1) * side, y * 2 - 1)
}

/** Hands [onMove] where the finger is, as shares of the width and height. */
@Composable
private fun Modifier.dragged(onMove: (Offset) -> Unit): Modifier {
    val report by rememberUpdatedState(onMove)
    return pointerInput(Unit) {
        fun at(p: Offset) = report(Offset((p.x / size.width).coerceIn(0f, 1f), (p.y / size.height).coerceIn(0f, 1f)))
        awaitEachGesture {
            val down = awaitFirstDown()
            at(down.position)
            drag(down.id) {
                at(it.position)
                it.consume()
            }
        }
    }
}

/** A row of colours with its name at the start, or over it where the row is full. */
@Composable
fun DiscRow(label: String, discs: @Composable () -> Unit) = FormRow(label) {
    Layout(discs) { all, constraints ->
        val gap = GlimMetrics.space3.roundToPx()
        val size = minOf(DISC.roundToPx(), (constraints.maxWidth - gap * (all.size - 1)) / all.size)
        val placed = all.map { it.measure(Constraints.fixed(size, size)) }
        layout(all.size * (size + gap) - gap, size) { placed.forEachIndexed { i, p -> p.placeRelative(i * (size + gap), 0) } }
    }
}
