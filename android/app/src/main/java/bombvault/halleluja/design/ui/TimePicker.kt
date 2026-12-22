package bombvault.halleluja.design.ui

import androidx.compose.animation.Crossfade
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.tween
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.gestures.awaitEachGesture
import androidx.compose.foundation.gestures.awaitFirstDown
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxScope
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.BiasAlignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.platform.LocalLayoutDirection
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.ProgressBarRangeInfo
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.progressBarRangeInfo
import androidx.compose.ui.semantics.selected
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.setProgress
import androidx.compose.ui.semantics.stateDescription
import androidx.compose.ui.unit.LayoutDirection
import androidx.compose.ui.unit.dp
import bombvault.halleluja.design.R
import bombvault.halleluja.design.model.ClockFace
import bombvault.halleluja.design.model.nearestTurn
import io.github.junkerderprovinz.glimstone.GlimGlyphs
import io.github.junkerderprovinz.glimstone.GlimMetrics
import io.github.junkerderprovinz.glimstone.GlimText
import io.github.junkerderprovinz.glimstone.GlimTextStep
import io.github.junkerderprovinz.glimstone.GlimTheme
import io.github.junkerderprovinz.glimstone.GlimType
import io.github.junkerderprovinz.glimstone.glimOutline
import io.github.junkerderprovinz.glimstone.glimSurface
import kotlin.math.cos
import kotlin.math.roundToInt
import kotlin.math.sin

private val FACE = 240.dp
private val NUMBER = 36.dp

/** A field with a time of day that opens a clock face, whose hand picks the hour and then the minute. */
@Composable
fun TimePicker(minutes: Int, onPick: (Int) -> Unit) =
    Opener(stringResource(R.string.ui_time), clockText(minutes), GlimGlyphs.clock, atEnd = false) { close -> Clock(minutes, onPick, close) }

@Composable
private fun Clock(minutes: Int, onPick: (Int) -> Unit, close: () -> Unit) {
    var time by remember { mutableIntStateOf(minutes) }
    var face by remember { mutableStateOf(ClockFace.Hours) }
    val set = { on: ClockFace, value: Int -> time = on.put(time, value); onPick(time) }
    // A clock reading runs left to right in every language.
    CompositionLocalProvider(LocalLayoutDirection provides LayoutDirection.Ltr) {
        Column(Modifier.padding(GlimMetrics.space6), Arrangement.spacedBy(GlimMetrics.space6), Alignment.CenterHorizontally) {
            Row(horizontalArrangement = Arrangement.spacedBy(GlimMetrics.space2), verticalAlignment = Alignment.CenterVertically) {
                Half(stringResource(R.string.ui_hour), ClockFace.Hours, time, face == ClockFace.Hours, { face = it }, set)
                GlimText(":", step = GlimTextStep.Status, color = GlimTheme.colors.stoneTextMuted)
                Half(stringResource(R.string.ui_minute), ClockFace.Minutes, time, face == ClockFace.Minutes, { face = it }, set)
            }
            Dial(face, face.of(time), { time = face.put(time, it) }) {
                onPick(time)
                if (face == ClockFace.Hours) face = ClockFace.Minutes else close()
            }
        }
    }
}

@Composable
private fun Half(label: String, face: ClockFace, time: Int, on: Boolean, onFace: (ClockFace) -> Unit, onSet: (ClockFace, Int) -> Unit) {
    val c = GlimTheme.colors
    val value = face.of(time)
    val text = "%02d".format(value)
    Box(
        Modifier
            .size(64.dp, 48.dp)
            .glimSurface(if (on) c.accentSoft else Color.Transparent, glimOutline(c.shape.control))
            .clickable(remember { MutableInteractionSource() }, indication = null, role = Role.Tab) { onFace(face) }
            .semantics(mergeDescendants = true) {
                contentDescription = label
                stateDescription = text
                selected = on
                progressBarRangeInfo = ProgressBarRangeInfo(value.toFloat(), 0f..face.last.toFloat(), face.last - 1)
                setProgress { onSet(face, it.roundToInt().coerceIn(0, face.last)); true }
            },
        contentAlignment = Alignment.Center,
    ) { GlimText(text, Modifier.clearAndSetSemantics {}, GlimTextStep.Status, GlimType.strong) }
}

// The segments above carry every value for a screen reader, so the face stays silent.
@Composable
private fun Dial(face: ClockFace, value: Int, onPoint: (Int) -> Unit, onDone: () -> Unit) {
    val c = GlimTheme.colors
    val motion = GlimTheme.motion
    val point by rememberUpdatedState(onPoint)
    val done by rememberUpdatedState(onDone)
    val shown by rememberUpdatedState(face)
    var turn by remember { mutableStateOf(face.angleOf(value)) }
    turn = nearestTurn(turn, face.angleOf(value))
    val angle by animateFloatAsState(turn, tween(motion.controlDur, easing = motion.spring), label = "hand")
    val reach by animateFloatAsState(if (face.isInner(value)) ClockFace.INNER else ClockFace.OUTER, tween(motion.controlDur, easing = motion.spring), label = "reach")
    val marked = value in face.marks
    Box(
        Modifier
            .size(FACE)
            .clip(CircleShape)
            .background(c.fieldRest)
            .pointerInput(Unit) {
                awaitEachGesture {
                    var at = awaitFirstDown()
                    val middle = size.width / 2f
                    while (true) {
                        at.consume()
                        point(shown.valueAt(at.position.x / middle - 1, at.position.y / middle - 1))
                        if (!at.pressed) break
                        at = awaitPointerEvent().changes.firstOrNull { it.id == at.id } ?: return@awaitEachGesture
                    }
                    done()
                }
            }
            .drawBehind {
                val radius = size.width / 2
                val radians = Math.toRadians(angle.toDouble())
                val tip = center + Offset((sin(radians) * reach * radius).toFloat(), (-cos(radians) * reach * radius).toFloat())
                drawLine(c.accent, center, tip, 2.dp.toPx())
                drawCircle(c.accent, 4.dp.toPx(), center)
                drawCircle(c.accent, NUMBER.toPx() / 2, tip)
                if (!marked) drawCircle(c.accentContrast, 2.5.dp.toPx(), tip)
            }
            .clearAndSetSemantics {},
    ) {
        Crossfade(face, animationSpec = tween(motion.fadeDur), label = "face") { current ->
            Box(Modifier.fillMaxSize()) {
                current.marks.forEach { Mark(current, it, current == face && it == value) }
            }
        }
    }
}

@Composable
private fun BoxScope.Mark(face: ClockFace, value: Int, chosen: Boolean) {
    val c = GlimTheme.colors
    val inner = face.isInner(value)
    val radians = Math.toRadians(face.angleOf(value).toDouble())
    // The alignment moves the box within what it leaves free, so the ring's share of the radius grows by that much.
    val reach = (if (inner) ClockFace.INNER else ClockFace.OUTER) * (FACE / (FACE - NUMBER))
    Box(
        Modifier.size(NUMBER).align(BiasAlignment((sin(radians) * reach).toFloat(), (-cos(radians) * reach).toFloat())),
        contentAlignment = Alignment.Center,
    ) {
        GlimText(
            if (face == ClockFace.Hours && !inner) "$value" else "%02d".format(value),
            step = if (inner) GlimTextStep.Meta else GlimTextStep.Body,
            weight = if (chosen) GlimType.strong else GlimType.regular,
            color = if (chosen) c.accentContrast else if (inner) c.stoneTextSub else c.stoneText,
            maxLines = 1,
        )
    }
}
