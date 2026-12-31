package bombvault.halleluja.design.ui

import androidx.activity.compose.BackHandler
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.tween
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.slideInVertically
import androidx.compose.animation.slideOutVertically
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.gestures.Orientation
import androidx.compose.foundation.gestures.draggable
import androidx.compose.foundation.gestures.rememberDraggableState
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxScope
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.ime
import androidx.compose.foundation.layout.navigationBars
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.union
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.windowInsetsPadding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyListScope
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.SideEffect
import androidx.compose.runtime.compositionLocalOf
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.draw.clip
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.input.nestedscroll.NestedScrollConnection
import androidx.compose.ui.input.nestedscroll.NestedScrollSource
import androidx.compose.ui.input.nestedscroll.nestedScroll
import androidx.compose.ui.layout.Layout
import androidx.compose.ui.layout.onSizeChanged
import androidx.compose.ui.platform.LocalView
import androidx.compose.ui.platform.LocalWindowInfo
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.paneTitle
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.Constraints
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.Velocity
import androidx.compose.ui.unit.dp
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import androidx.compose.ui.window.DialogWindowProvider
import bombvault.halleluja.design.R
import io.github.junkerderprovinz.glimstone.GlimArt
import io.github.junkerderprovinz.glimstone.GlimArtData
import io.github.junkerderprovinz.glimstone.GlimGlyph
import io.github.junkerderprovinz.glimstone.GlimGlyphData
import io.github.junkerderprovinz.glimstone.GlimGlyphs
import io.github.junkerderprovinz.glimstone.GlimMetrics
import io.github.junkerderprovinz.glimstone.GlimText
import io.github.junkerderprovinz.glimstone.GlimTextStep
import io.github.junkerderprovinz.glimstone.GlimTheme
import io.github.junkerderprovinz.glimstone.glimOutline
import io.github.junkerderprovinz.glimstone.glimSurface
import io.github.junkerderprovinz.glimstone.isLight
import kotlin.math.roundToInt
import kotlinx.coroutines.launch

private const val FLING = 1200f

/** Whether the app is locked. Its windows would stand over the lock screen. */
val LocalLocked = compositionLocalOf { false }

/**
 * A window that comes up from below, with a grip and a plain title. It is swiped down to close, from
 * its head at any time and from its body while that stands at the top. [actions] get a function that
 * closes the window with the same slide. With a [list] the [content] stands still over it. A window
 * that asks leads with a [picture], and the title stands under it as the question.
 *
 * A window with a [brand] shows a page of that service in its [content]. It is as tall as the screen
 * allows and only closes by its buttons or by Back, which [onBack] may use up for the page.
 */
@Composable
fun BottomSheet(
    title: String,
    onClose: () -> Unit,
    tip: String? = null,
    sub: String? = null,
    picture: GlimArtData? = null,
    brand: BrandBand? = null,
    onBack: () -> Boolean = { false },
    actions: (@Composable (close: () -> Unit) -> Unit)? = null,
    list: (LazyListScope.() -> Unit)? = null,
    content: @Composable ColumnScope.() -> Unit,
) {
    // One that comes up by itself behind the lock screen waits for the lock to open.
    val locked = LocalLocked.current
    var called by remember { mutableStateOf(!locked) }
    if (!locked) called = true
    if (!called) return
    val motion = GlimTheme.motion
    val scope = rememberCoroutineScope()
    var height by remember { mutableIntStateOf(0) }
    val down = remember { Animatable(1f) }
    LaunchedEffect(Unit) { down.animateTo(0f, tween(motion.modalDur, easing = motion.ease)) }
    val leave: () -> Unit = {
        scope.launch {
            down.animateTo(1f, tween(motion.modalDur, easing = motion.ease))
            onClose()
        }
    }
    val drag: (Float) -> Unit = { by -> if (height > 0) scope.launch { down.snapTo((down.value + by / height).coerceIn(0f, 1f)) } }
    val drop: (Float) -> Unit = { speed ->
        if (down.value > 0.25f || speed > FLING) leave() else scope.launch { down.animateTo(0f, tween(motion.controlDur, easing = motion.ease)) }
    }
    Dialog({ if (!onBack()) leave() }, DialogProperties(usePlatformDefaultWidth = false, decorFitsSystemWindows = false)) {
        val window = (LocalView.current.parent as? DialogWindowProvider)?.window
        SideEffect { window?.setDimAmount(0f) }
        val c = GlimTheme.colors
        Box(Modifier.fillMaxSize(), contentAlignment = Alignment.BottomCenter) {
            Box(
                Modifier.fillMaxSize().alpha(1f - down.value).background(c.glimScrim)
                    .clickable(remember { MutableInteractionSource() }, indication = null, enabled = brand == null, onClick = leave),
            )
            val corner = glimOutline(c.shape.card)
            Column(
                Modifier
                    .windowInsetsPadding(WindowInsets.navigationBars.union(WindowInsets.ime))
                    .padding(GlimMetrics.space4)
                    .fillMaxWidth()
                    .then(LocalWindowInfo.current.containerDpSize.height.let { if (brand == null) Modifier.heightIn(max = it * 0.85f) else Modifier.height(it * 0.95f) })
                    .onSizeChanged { height = it.height }
                    .offset { IntOffset(0, (down.value * height * 1.1f).roundToInt()) }
                    .glimSurface(c.surfaceOverlay, corner, GlimTheme.lighting.modal)
                    .semantics { paneTitle = title },
            ) {
                if (brand != null) {
                    BrandHead(brand, title)
                    Column(Modifier.weight(1f).padding(horizontal = GlimMetrics.space4).padding(top = GlimMetrics.space4), content = content)
                    if (actions != null) EqualButtons { actions(leave) }
                    return@Column
                }
                Column(Modifier.fillMaxWidth().draggable(rememberDraggableState(drag), Orientation.Vertical, onDragStopped = { drop(it) })) {
                    if (picture != null && roomForPicture(LocalWindowInfo.current.containerDpSize.height)) {
                        PictureBand(picture)
                    } else {
                        Grip(Modifier.align(Alignment.CenterHorizontally).padding(top = GlimMetrics.space4), c.stoneSurface3)
                    }
                    val words = Modifier.padding(horizontal = GlimMetrics.space8)
                    if (picture == null) {
                        Named(title, tip, words.padding(top = GlimMetrics.space4).heightIn(min = 28.dp), GlimTextStep.Title)
                        if (sub != null) GlimText(sub, words.padding(top = GlimMetrics.space2), GlimTextStep.Subline, color = c.stoneTextSub)
                    } else {
                        Named(title, tip, words.padding(top = GlimMetrics.space8).semantics(mergeDescendants = true) { heading() }, GlimTextStep.Status)
                        if (sub != null) GlimText(sub, words.padding(top = GlimMetrics.space3), color = c.stoneTextSub)
                    }
                    Spacer(Modifier.height(GlimMetrics.space4))
                }
                val pull = Modifier.nestedScroll(remember { PullDown(drag, drop) { down.value > 0f } })
                val sides = Modifier.padding(horizontal = GlimMetrics.space8, vertical = GlimMetrics.space3)
                Column(
                    if (list == null) Modifier.weight(1f, fill = false).then(pull).verticalScroll(rememberScrollState()).then(sides) else sides,
                    verticalArrangement = Arrangement.spacedBy(GlimMetrics.space4),
                    content = content,
                )
                if (list != null) {
                    LazyColumn(
                        Modifier.weight(1f, fill = false).then(pull).fillMaxWidth(),
                        contentPadding = PaddingValues(horizontal = GlimMetrics.space8, vertical = GlimMetrics.space3),
                        verticalArrangement = Arrangement.spacedBy(GlimMetrics.space2),
                        content = list,
                    )
                }
                if (actions != null) EqualButtons { actions(leave) }
            }
        }
    }
}

// On a window lower than this the question and the buttons need the room.
private val PICTURE_FROM = 480.dp

internal fun roomForPicture(window: Dp): Boolean = window >= PICTURE_FROM

/** A service's [logo] on the [ground] it is drawn for. */
class BrandBand(val ground: Color, val logo: @Composable () -> Unit)

/** The logo of a service across the top of its window, or its [name] where the window is too low. */
@Composable
private fun BrandHead(brand: BrandBand, name: String) {
    if (!roomForPicture(LocalWindowInfo.current.containerDpSize.height)) {
        Named(name, null, Modifier.padding(horizontal = GlimMetrics.space8).padding(top = GlimMetrics.space8), GlimTextStep.Title)
        return
    }
    val corner = GlimTheme.colors.shape.card.dp
    Box(
        Modifier
            .fillMaxWidth()
            .height(88.dp)
            .clip(RoundedCornerShape(topStart = corner, topEnd = corner))
            .background(brand.ground)
            .semantics { heading(); contentDescription = name },
        contentAlignment = Alignment.Center,
    ) { brand.logo() }
}

/** The [picture] of what a yes sets off, across the top of a window with the grip on it. */
@Composable
private fun PictureBand(picture: GlimArtData) {
    val c = GlimTheme.colors
    val corner = c.shape.card.dp
    Column(
        Modifier
            .fillMaxWidth()
            .clip(RoundedCornerShape(topStart = corner, topEnd = corner))
            // On the dark ramps stoneSurface2 all but matches the window, and the band would vanish.
            .background(if (c.isLight) c.stoneSurface2 else c.stoneSurface)
            .padding(top = GlimMetrics.space4, bottom = GlimMetrics.space8),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.spacedBy(GlimMetrics.space6),
    ) {
        Grip(Modifier, c.toggleOff)
        GlimArt(picture, Modifier.width(136.dp))
    }
}

@Composable
private fun Grip(modifier: Modifier, color: Color) = Box(modifier.size(36.dp, 4.dp).glimSurface(color, glimOutline(2f)))

// The buttons of a window stand at its end, each as wide as the widest of them, or one above the other
// where their words do not fit side by side. The second set is only measured: a least width from outside
// takes the place of a button's own, which leaves the room its words need.
@Composable
private fun EqualButtons(buttons: @Composable () -> Unit) = Layout(listOf(buttons, buttons), Modifier.fillMaxWidth().padding(GlimMetrics.space8)) { (items, probes), constraints ->
    val gap = GlimMetrics.space4.roundToPx()
    val room = (constraints.maxWidth - gap * (items.size - 1)) / items.size
    if (probes.maxOf { it.measure(Constraints(minWidth = 1)).width } > room) {
        val placed = items.map { it.measure(Constraints.fixedWidth(constraints.maxWidth)) }
        return@Layout layout(constraints.maxWidth, placed.sumOf { it.height } + gap * (items.size - 1)) {
            var y = 0
            placed.asReversed().forEach { b ->
                b.placeRelative(0, y)
                y += b.height + gap
            }
        }
    }
    val width = items.maxOf { it.maxIntrinsicWidth(Constraints.Infinity) }.coerceAtMost(room)
    val placed = items.map { it.measure(Constraints.fixedWidth(width)) }
    layout(constraints.maxWidth, placed.maxOf { it.height }) {
        placed.forEachIndexed { i, b -> b.placeRelative(constraints.maxWidth - (items.size - i) * width - (items.size - 1 - i) * gap, 0) }
    }
}

// What the body cannot scroll any further moves the window instead.
private class PullDown(private val drag: (Float) -> Unit, private val drop: (Float) -> Unit, private val moved: () -> Boolean) : NestedScrollConnection {
    override fun onPreScroll(available: Offset, source: NestedScrollSource): Offset {
        if (!moved() || source != NestedScrollSource.UserInput) return Offset.Zero
        drag(available.y)
        return available
    }

    override fun onPostScroll(consumed: Offset, available: Offset, source: NestedScrollSource): Offset {
        if (available.y <= 0f || source != NestedScrollSource.UserInput) return Offset.Zero
        drag(available.y)
        return available
    }

    override suspend fun onPreFling(available: Velocity): Velocity {
        if (!moved()) return Velocity.Zero
        drop(available.y)
        return available
    }
}

/** One entry of a [Fab]. */
class FabEntry(val label: String, val glyph: GlimGlyphData, val main: Boolean = false, val onClick: () -> Unit)

/** The floating button at the lower end of a page, which opens its [entries] above itself. */
@Composable
fun BoxScope.Fab(label: String, glyph: GlimGlyphData, entries: List<FabEntry>) {
    var open by remember { mutableStateOf(false) }
    BackHandler(open) { open = false }
    val c = GlimTheme.colors
    val motion = GlimTheme.motion
    AnimatedVisibility(open, Modifier.matchParentSize(), enter = fadeIn(tween(motion.contentDur)), exit = fadeOut(tween(motion.contentDur))) {
        Box(Modifier.fillMaxSize().background(c.glimScrim).clickable(remember { MutableInteractionSource() }, indication = null) { open = false })
    }
    Column(
        Modifier.align(Alignment.BottomEnd).padding(GlimMetrics.space8),
        horizontalAlignment = Alignment.End,
        verticalArrangement = Arrangement.spacedBy(GlimMetrics.space6),
    ) {
        AnimatedVisibility(
            open,
            enter = fadeIn(tween(motion.contentDur)) + slideInVertically(tween(motion.contentDur, easing = motion.ease)) { it / 6 },
            exit = fadeOut(tween(motion.contentDur)) + slideOutVertically(tween(motion.contentDur, easing = motion.ease)) { it / 6 },
        ) {
            Column(horizontalAlignment = Alignment.End, verticalArrangement = Arrangement.spacedBy(GlimMetrics.space4)) {
                entries.forEach { e ->
                    Btn(e.label, e.glyph, { open = false; e.onClick() }, main = e.main, key = true)
                }
            }
        }
        val name = if (open) stringResource(R.string.ui_close) else label
        Box(
            Modifier
                .size(56.dp)
                .glimSurface(c.accent, glimOutline(c.shape.card), GlimTheme.lighting.float, GlimTheme.lighting.sheen)
                .clickable(remember { MutableInteractionSource() }, indication = null, role = Role.Button) { open = !open }
                .semantics { contentDescription = name },
            contentAlignment = Alignment.Center,
        ) { GlimGlyph(if (open) GlimGlyphs.close else glyph, size = if (open) 20.dp else 24.dp, color = c.accentContrast) }
    }
}
