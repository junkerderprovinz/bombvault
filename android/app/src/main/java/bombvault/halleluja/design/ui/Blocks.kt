package bombvault.halleluja.design.ui

import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.animateColorAsState
import androidx.compose.animation.core.tween
import androidx.compose.animation.expandVertically
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.shrinkVertically
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.IntrinsicSize
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.RowScope
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.requiredWidth
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.selection.toggleable
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.compositeOver
import androidx.compose.ui.layout.Layout
import androidx.compose.ui.layout.layout
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.LocalWindowInfo
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.stateDescription
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.Constraints
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.IntRect
import androidx.compose.ui.unit.IntSize
import androidx.compose.ui.unit.LayoutDirection
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import androidx.compose.ui.window.Popup
import androidx.compose.ui.window.PopupPositionProvider
import androidx.compose.ui.window.PopupProperties
import bombvault.halleluja.design.R
import io.github.junkerderprovinz.glimstone.GlimArt
import io.github.junkerderprovinz.glimstone.GlimArtData
import io.github.junkerderprovinz.glimstone.GlimAskRow
import io.github.junkerderprovinz.glimstone.GlimBadge
import io.github.junkerderprovinz.glimstone.GlimBadgeTone
import io.github.junkerderprovinz.glimstone.GlimButtonRow
import io.github.junkerderprovinz.glimstone.GlimCard
import io.github.junkerderprovinz.glimstone.GlimGlyph
import io.github.junkerderprovinz.glimstone.GlimGlyphData
import io.github.junkerderprovinz.glimstone.GlimGlyphs
import io.github.junkerderprovinz.glimstone.GlimInfoIcon
import io.github.junkerderprovinz.glimstone.GlimListRow
import io.github.junkerderprovinz.glimstone.GlimMetrics
import io.github.junkerderprovinz.glimstone.GlimNotice
import io.github.junkerderprovinz.glimstone.GlimNoticeTone
import io.github.junkerderprovinz.glimstone.GlimSwitch
import io.github.junkerderprovinz.glimstone.GlimText
import io.github.junkerderprovinz.glimstone.GlimTextStep
import io.github.junkerderprovinz.glimstone.GlimTheme
import io.github.junkerderprovinz.glimstone.GlimType
import io.github.junkerderprovinz.glimstone.LocalGlimColors
import io.github.junkerderprovinz.glimstone.accentGlyph
import io.github.junkerderprovinz.glimstone.glimOutline
import io.github.junkerderprovinz.glimstone.glimSurface
import io.github.junkerderprovinz.glimstone.glimType

// Blocks GlimStone has no component for yet. They read the theme's tokens only.

private val NOTCH = 22.dp
private val CARD_PAD = 20.dp

/** A card with its name in the notch and, where [tip] explains it, an info bubble beside the name. */
@Composable
fun Card(title: String? = null, tip: String? = null, modifier: Modifier = Modifier, content: @Composable ColumnScope.() -> Unit) = Hued(modifier.fillMaxWidth()) {
    val body = @Composable { Column(verticalArrangement = Arrangement.spacedBy(GlimMetrics.space1), content = content) }
    if (tip == null || title == null) {
        GlimCard(title = title) { body() }
    } else {
        Box(propagateMinConstraints = true) {
            GlimCard(padding = PaddingValues(start = CARD_PAD, end = CARD_PAD, top = CARD_PAD + GlimMetrics.space8, bottom = CARD_PAD)) { body() }
            TipNotch(title, tip)
        }
    }
}

/** The buttons under a card's content, the main one last. [spaced] is the room the column around them leaves above them anyway. */
@Composable
fun CardActions(spaced: Dp = GlimMetrics.space1, buttons: @Composable () -> Unit) =
    GlimButtonRow(Modifier.padding(top = GlimMetrics.space8 - spaced), buttons)

/** Lets a button under a centred picture fill the width of a phone. */
@Composable
fun Modifier.wideOnPhone(): Modifier = if (LocalWindowInfo.current.containerDpSize.width < 600.dp) fillMaxWidth() else this

@Composable
private fun TipNotch(title: String, tip: String) {
    val c = GlimTheme.colors
    Box {
        Row(
            Modifier
                .offset(x = CARD_PAD, y = -NOTCH / 2)
                .height(NOTCH)
                .glimSurface(c.accent, glimOutline(c.shape.pill), GlimTheme.lighting.notch)
                .padding(start = GlimMetrics.space6, end = GlimMetrics.space3),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Text(
                title.uppercase(),
                Modifier.semantics { heading() },
                maxLines = 1,
                style = glimType(GlimMetrics.textMeta, 0.1f, GlimType.medium, c.accentContrast),
            )
            InfoBubble(tip, c.accentContrast, NOTCH)
        }
    }
}

/** The small sign that opens [text] in a bubble over the page. */
@Composable
fun InfoBubble(text: String, color: Color = GlimTheme.colors.stoneTextMuted, size: Dp = 28.dp) {
    var open by remember { mutableStateOf(false) }
    val name = stringResource(R.string.ui_explain)
    Box(
        Modifier
            .size(size)
            .clickable(remember { MutableInteractionSource() }, indication = null, role = Role.Button) { open = true }
            .semantics { contentDescription = name },
        contentAlignment = Alignment.Center,
    ) {
        GlimInfoIcon(color = color)
        if (open) Float({ open = false }) { GlimText(text, Modifier.widthIn(max = 280.dp).padding(horizontal = 12.dp, vertical = 10.dp), GlimTextStep.Subline, color = GlimTheme.colors.stoneText) }
    }
}

/** Something that floats beside the part it belongs to: a bubble, a list or a picker. It closes on a press outside. */
@Composable
fun Float(onClose: () -> Unit, atStart: Boolean = false, content: @Composable () -> Unit) {
    val edge = with(LocalDensity.current) { 8.dp.roundToPx() }
    Popup(remember(edge, atStart) { Beside(edge, atStart) }, onClose, PopupProperties(focusable = true)) {
        val c = GlimTheme.colors
        Box(Modifier.glimSurface(c.surfaceOverlay, glimOutline(c.shape.control), GlimTheme.lighting.float)) { content() }
    }
}

private class Beside(private val edge: Int, private val atStart: Boolean) : PopupPositionProvider {
    override fun calculatePosition(anchorBounds: IntRect, windowSize: IntSize, layoutDirection: LayoutDirection, popupContentSize: IntSize): IntOffset {
        val x = when {
            !atStart -> anchorBounds.center.x - popupContentSize.width / 2
            layoutDirection == LayoutDirection.Ltr -> anchorBounds.left
            else -> anchorBounds.right - popupContentSize.width
        }
        val below = anchorBounds.bottom + edge
        val fits = below + popupContentSize.height <= windowSize.height - edge
        val y = if (fits) below else anchorBounds.top - edge - popupContentSize.height
        return IntOffset(
            x.coerceIn(edge, maxOf(edge, windowSize.width - popupContentSize.width - edge)),
            y.coerceIn(edge, maxOf(edge, windowSize.height - popupContentSize.height - edge)),
        )
    }
}

/** A name with its info bubble. */
@Composable
fun Named(text: String, tip: String?, modifier: Modifier = Modifier, step: GlimTextStep = GlimTextStep.Body, color: Color = GlimTheme.colors.stoneText) {
    Row(modifier, verticalAlignment = Alignment.CenterVertically) {
        GlimText(text, Modifier.weight(1f, fill = false), step, if (step == GlimTextStep.Body) GlimType.regular else GlimType.strong, color)
        if (tip != null) InfoBubble(tip)
    }
}

/** The quiet heading over a group inside a window. */
@Composable
fun GroupHead(text: String, tip: String? = null) = Named(text, tip, Modifier.padding(top = GlimMetrics.space6), GlimTextStep.Meta, GlimTheme.colors.stoneTextSub)

/** The tinted square a row starts with. */
@Composable
fun Tile(glyph: GlimGlyphData) {
    val c = GlimTheme.colors
    Box(Modifier.size(40.dp).glimSurface(c.accentSoft, glimOutline(c.shape.control)), contentAlignment = Alignment.Center) {
        GlimGlyph(glyph, size = 22.dp, color = c.accentGlyph)
    }
}

@Composable
private fun Chevron() = GlimGlyph(GlimGlyphs.forward, size = 18.dp, color = GlimTheme.colors.stoneTextSub)

// A row's press surface reaches past its words, so the words stay in line with the rest of the card.
private fun Modifier.reachOut(): Modifier = layout { measurable, constraints ->
    val by = GlimMetrics.space4.roundToPx()
    val placeable = measurable.measure(constraints.copy(minWidth = constraints.maxWidth + by * 2, maxWidth = constraints.maxWidth + by * 2))
    layout(constraints.maxWidth, placeable.height) { placeable.place(-by, 0) }
}

/** A row of a list. One that [opens] something ends in a chevron, and a [dim] one stands back by its name alone. */
@Composable
fun ListRow(
    name: String,
    modifier: Modifier = Modifier,
    glyph: GlimGlyphData? = null,
    lead: (@Composable () -> Unit)? = null,
    sub: String? = null,
    selected: Boolean = false,
    dim: Boolean = false,
    onClick: (() -> Unit)? = null,
    onLongClick: (() -> Unit)? = null,
    longClickLabel: String? = null,
    opens: Boolean = onClick != null,
    end: (@Composable RowScope.() -> Unit)? = null,
) = Hued(active = selected) {
    val colors = GlimTheme.colors
    CompositionLocalProvider(LocalGlimColors provides if (dim) colors.copy(stoneText = colors.stoneTextMuted) else colors) {
        GlimListRow(
            name,
            modifier.reachOut().heightIn(min = LocalLook.current.density.row.dp),
            lead = lead ?: glyph?.let { { Tile(it) } },
            meta = sub,
            selected = selected,
            onClick = onClick,
            onLongClick = onLongClick,
            longClickLabel = longClickLabel,
            end = {
                end?.invoke(this)
                if (opens) Chevron()
            },
        )
    }
}

// What a name needs beside a button, in letters of its own size, before the button goes below it.
private const val NAME_ROOM = 7

/** A button in a row, which is no wider than its words need so that the name keeps its room. */
fun Modifier.snug(): Modifier = widthIn(min = GlimMetrics.btnWXs)

/** A row of a list with buttons at its end, or below the name where they would squeeze it. [acts] hears whether one of them asks. */
@Composable
fun ActRow(name: String, glyph: GlimGlyphData?, sub: String?, onClick: (() -> Unit)? = null, acts: @Composable RowScope.(asking: Boolean) -> Unit) =
    GlimAskRow(Modifier.fillMaxWidth()) { asking ->
        NameAndEnd({ ListRow(name, glyph = glyph, sub = sub, onClick = onClick) }, { acts(asking) }, Modifier, lead = if (glyph == null) 0.dp else 40.dp + GlimMetrics.space5)
    }

/** Puts [end] beside [name], or below it where the name would keep too little room. [lead] is what stands before the name in its own row. */
@Composable
fun NameAndEnd(
    name: @Composable () -> Unit,
    end: @Composable RowScope.() -> Unit,
    modifier: Modifier,
    lead: Dp = 0.dp,
    align: Alignment.Vertical = Alignment.CenterVertically,
) = Layout({
    name()
    Row(horizontalArrangement = Arrangement.spacedBy(GlimMetrics.space4), verticalAlignment = Alignment.CenterVertically, content = end)
}, modifier) { (first, last), constraints ->
    val width = constraints.maxWidth
    val gap = GlimMetrics.space5.roundToPx()
    val need = last.maxIntrinsicWidth(Constraints.Infinity)
    val left = width - need - gap
    if (need == 0 || left >= lead.roundToPx() + NAME_ROOM * 14.sp.roundToPx()) {
        val n = first.measure(Constraints.fixedWidth(if (need == 0) width else left))
        val e = last.measure(Constraints())
        val height = maxOf(n.height, e.height)
        layout(width, height) {
            n.placeRelative(0, align.align(n.height, height))
            e.placeRelative(width - e.width, align.align(e.height, height))
        }
    } else {
        val n = first.measure(Constraints.fixedWidth(width))
        val e = last.measure(Constraints(maxWidth = width))
        val pad = GlimMetrics.space3.roundToPx()
        layout(width, n.height + e.height + pad * 2) {
            n.placeRelative(0, 0)
            e.placeRelative(width - e.width, n.height + pad)
        }
    }
}

/** A row whose name may carry an info bubble and wraps where it is long. With [picked] it is a choice that fills with the accent wash while it is on. */
@Composable
fun TipRow(
    name: String,
    tip: String?,
    glyph: GlimGlyphData? = null,
    modifier: Modifier = Modifier,
    lead: @Composable () -> Unit = { glyph?.let { Tile(it) } },
    sub: String? = null,
    picked: Boolean? = null,
    enabled: Boolean = true,
    onClick: (() -> Unit)? = null,
    end: (@Composable RowScope.() -> Unit)? = null,
) = Hued(active = picked == true) {
    val c = GlimTheme.colors
    val motion = GlimTheme.motion
    val ground by animateColorAsState(
        when (picked) {
            null -> Color.Transparent
            true -> c.accentSoft
            false -> c.stoneSurface2
        },
        tween(motion.controlDur, easing = motion.ease),
        label = "ground",
    )
    val state = picked?.let { stringResource(if (it) R.string.ui_on else R.string.ui_off) }
    Row(
        modifier
            .then(if (picked == null) Modifier.reachOut() else Modifier)
            .fillMaxWidth()
            .heightIn(min = LocalLook.current.density.row.dp)
            .glimSurface(ground, glimOutline(c.shape.control))
            .then(if (onClick != null) Modifier.clickable(remember { MutableInteractionSource() }, null, enabled, role = if (picked == null) Role.Button else Role.Checkbox, onClick = onClick) else Modifier)
            .then(if (state != null) Modifier.semantics { stateDescription = state } else Modifier)
            .padding(horizontal = if (picked == null) GlimMetrics.space4 else GlimMetrics.space6, vertical = GlimMetrics.space4),
        horizontalArrangement = Arrangement.spacedBy(GlimMetrics.space5),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Box(Modifier.alpha(if (enabled) 1f else 0.45f)) { lead() }
        NameAndEnd({
            Column {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    GlimText(name, Modifier.weight(1f, fill = false), GlimTextStep.Body, GlimType.medium, if (enabled) c.stoneText else c.stoneTextMuted)
                    if (tip != null) InfoBubble(tip)
                }
                if (sub != null) GlimText(sub, step = GlimTextStep.Subline, color = if (enabled) c.stoneTextSub else c.stoneTextMuted)
            }
        }, end ?: {}, Modifier.weight(1f))
        if (onClick != null && picked == null) Chevron()
    }
}

/** A setting: its name at the start and its control at the end, or under the name where both do not fit. A [wide] control takes the room there is. */
@Composable
fun FormRow(label: String, tip: String? = null, wide: Boolean = false, dim: Boolean = false, control: @Composable () -> Unit) {
    val color = if (dim) GlimTheme.colors.stoneTextMuted else GlimTheme.colors.stoneText
    Layout({ Named(label, tip, color = color); Box(propagateMinConstraints = true) { control() } }, Modifier.fillMaxWidth().padding(vertical = GlimMetrics.space3)) { (name, slot), constraints ->
        val width = constraints.maxWidth
        val gap = GlimMetrics.space6.roundToPx()
        val n = name.measure(Constraints(maxWidth = width))
        val room = width - n.width - gap
        if (slot.maxIntrinsicWidth(Constraints.Infinity) <= room) {
            val k = slot.measure(Constraints(minWidth = if (wide) room else 0, maxWidth = room))
            val height = maxOf(n.height, k.height)
            layout(width, height) {
                n.placeRelative(0, (height - n.height) / 2)
                k.placeRelative(width - k.width, (height - k.height) / 2)
            }
        } else {
            val k = slot.measure(Constraints(minWidth = if (wide) width else 0, maxWidth = width))
            val under = n.height + GlimMetrics.space3.roundToPx()
            layout(width, under + k.height) {
                n.placeRelative(0, 0)
                k.placeRelative(width - k.width, under)
            }
        }
    }
}

@Composable
fun SwitchRow(label: String, value: Boolean, onChange: ((Boolean) -> Unit)?, tip: String? = null) {
    Row(
        Modifier.fillMaxWidth().heightIn(min = 44.dp),
        horizontalArrangement = Arrangement.spacedBy(GlimMetrics.space8),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Named(label, tip, Modifier.weight(1f), color = if (onChange != null) GlimTheme.colors.stoneText else GlimTheme.colors.stoneTextMuted)
        GlimSwitch(label, value, onChange, hideLabel = true)
    }
}

/** A picture over a title, centred, for what a page or window is about. */
@Composable
fun PictureHead(art: GlimArtData, title: String, tip: String? = null, sub: String? = null) {
    Column(Modifier.fillMaxWidth(), horizontalAlignment = Alignment.CenterHorizontally, verticalArrangement = Arrangement.spacedBy(GlimMetrics.space4)) {
        GlimArt(art, Modifier.width(96.dp))
        Row(verticalAlignment = Alignment.CenterVertically) {
            GlimText(title, Modifier.weight(1f, fill = false), GlimTextStep.Title, GlimType.strong, textAlign = TextAlign.Center)
            if (tip != null) InfoBubble(tip)
        }
        if (sub != null) GlimText(sub, step = GlimTextStep.Subline, color = GlimTheme.colors.stoneTextSub, textAlign = TextAlign.Center)
    }
}

/** A large choice on a card of its own, with its picture and a line on what it does. */
@Composable
fun PictureTile(title: String, sub: String, art: GlimArtData, selected: Boolean, onClick: () -> Unit) {
    val c = GlimTheme.colors
    val motion = GlimTheme.motion
    val fade = tween<Color>(motion.controlDur, easing = motion.ease)
    val ground by animateColorAsState(if (selected) c.accentSoft.compositeOver(c.stoneSurface) else c.stoneSurface, fade, label = "ground")
    val edge by animateColorAsState(if (selected) c.accent else c.accent.copy(alpha = 0f), fade, label = "edge")
    val state = stringResource(if (selected) R.string.ui_on else R.string.ui_off)
    val shape = glimOutline(c.shape.card)
    Column(
        Modifier
            .fillMaxWidth()
            .glimSurface(ground, shape, GlimTheme.lighting.raised)
            .border(2.dp, edge, shape)
            .toggleable(selected, remember { MutableInteractionSource() }, null, role = Role.Checkbox) { onClick() }
            .semantics { stateDescription = state }
            .padding(horizontal = GlimMetrics.space6, vertical = GlimMetrics.space7),
        horizontalAlignment = Alignment.CenterHorizontally,
        verticalArrangement = Arrangement.spacedBy(GlimMetrics.space3),
    ) {
        GlimArt(art, Modifier.requiredWidth(112.dp), small = true)
        GlimText(title, step = GlimTextStep.Body, weight = GlimType.medium, textAlign = TextAlign.Center)
        GlimText(sub, step = GlimTextStep.Subline, color = c.stoneTextSub, textAlign = TextAlign.Center)
    }
}

/** Two [tiles] side by side at one height, or one under the other where half the width would cut a word. */
@Composable
fun TilePair(tiles: @Composable () -> Unit) = Layout(tiles) { (first, second), constraints ->
    val gap = GlimMetrics.space6.roundToPx()
    val half = (constraints.maxWidth - gap) / 2
    val wide = maxOf(first.minIntrinsicWidth(Constraints.Infinity), second.minIntrinsicWidth(Constraints.Infinity)) > half
    if (wide) {
        val (a, b) = listOf(first, second).map { it.measure(Constraints(minWidth = constraints.maxWidth, maxWidth = constraints.maxWidth)) }
        layout(constraints.maxWidth, a.height + gap + b.height) {
            a.placeRelative(0, 0)
            b.placeRelative(0, a.height + gap)
        }
    } else {
        val height = maxOf(first.maxIntrinsicHeight(half), second.maxIntrinsicHeight(half))
        val (a, b) = listOf(first, second).map { it.measure(Constraints.fixed(half, height)) }
        layout(constraints.maxWidth, height) {
            a.placeRelative(0, 0)
            b.placeRelative(half + gap, 0)
        }
    }
}

/** Opens and closes by height what belongs to a setting above it. */
@Composable
fun Reveal(open: Boolean, content: @Composable ColumnScope.() -> Unit) {
    val motion = GlimTheme.motion
    AnimatedVisibility(
        open,
        enter = expandVertically(tween(motion.contentDur, easing = motion.ease)) + fadeIn(tween(motion.contentDur)),
        exit = shrinkVertically(tween(motion.contentDur, easing = motion.ease)) + fadeOut(tween(motion.contentDur)),
    ) { Column(content = content) }
}

@Composable
fun OkBadge(text: String) = GlimBadge(text, tone = GlimBadgeTone.Ok)

@Composable
fun FailBadge(text: String) = GlimBadge(text, tone = GlimBadgeTone.Fail)

/** Marks what still waits for the person. */
@Composable
fun OpenBadge() = GlimBadge(stringResource(R.string.ui_open_badge), tone = GlimBadgeTone.Warn)

/** A warning the person can close. [name] keeps it closed until the hidden notices are asked for again. */
@Composable
fun ClosableNotice(c: AppController, name: String, text: String) {
    if (name !in c.dismissed) GlimNotice(text, tone = GlimNoticeTone.Warn, onDismiss = { c.dismiss(name) }, dismissLabel = stringResource(R.string.ui_close))
}

/**
 * A place or an instance the app is connected to, as GlimStone draws a
 * connected service: its [mark] on a [strip] the card's whole height, then
 * its name and state, its [lines] and, at the foot, its [acts].
 */
@Composable
fun Conn(
    name: String,
    strip: Color,
    mark: @Composable () -> Unit,
    end: @Composable RowScope.() -> Unit = {},
    acts: (@Composable RowScope.() -> Unit)? = null,
    lines: @Composable ColumnScope.() -> Unit,
) {
    val c = GlimTheme.colors
    val shape = glimOutline(c.shape.pill)
    Row(Modifier.fillMaxWidth().height(IntrinsicSize.Min).heightIn(min = 132.dp).clip(shape).glimSurface(c.stoneSurface2, shape)) {
        Box(Modifier.width(72.dp).fillMaxHeight().background(strip), contentAlignment = Alignment.Center) { mark() }
        Column(Modifier.weight(1f).padding(start = 14.dp, end = 12.dp, top = 12.dp, bottom = 12.dp), verticalArrangement = Arrangement.spacedBy(5.dp)) {
            FlowRow(
                Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.SpaceBetween,
                verticalArrangement = Arrangement.spacedBy(5.dp),
                itemVerticalAlignment = Alignment.CenterVertically,
            ) {
                GlimText(name, Modifier.padding(end = GlimMetrics.space4), weight = GlimType.medium)
                Row(content = end)
            }
            lines()
            if (acts != null) {
                Spacer(Modifier.weight(1f))
                Row(
                    Modifier.fillMaxWidth(),
                    horizontalArrangement = Arrangement.spacedBy(6.dp, Alignment.End),
                    verticalAlignment = Alignment.CenterVertically,
                    content = acts,
                )
            }
        }
    }
}

/** While rows are marked, says how many of one list are and marks or frees all of that list, never more. */
@Composable
fun ListMarks(c: AppController, keys: List<String>, count: @Composable (marked: Int, of: Int) -> String) {
    if (!c.marked.active || keys.isEmpty()) return
    val marked = keys.count { it in c.marked }
    val all = marked == keys.size
    Row(Modifier.fillMaxWidth().padding(bottom = GlimMetrics.space4), horizontalArrangement = Arrangement.spacedBy(GlimMetrics.space4), verticalAlignment = Alignment.CenterVertically) {
        GlimText(count(marked, keys.size), Modifier.weight(1f), GlimTextStep.Meta, color = GlimTheme.colors.stoneTextSub)
        if (all) {
            Btn(stringResource(R.string.ui_sel_none), GlimGlyphs.clearSelection, { keys.forEach { c.marked.toggle(it) } })
        } else {
            Btn(stringResource(R.string.ui_sel_all), GlimGlyphs.selectAll, { c.marked.selectAll(keys) })
        }
    }
}

/** The waves of a Wi-Fi network in both styles, where the network glyph turns into wired boxes once it is drawn as a line. */
val WifiGlyph = GlimGlyphData(
    "Wifi", GlimGlyphs.network.viewBox,
    "E;M3.916 3.381a8.056 8.056 0 0 1 8.782 1.747 0.75 0.75 0 1 0 1.06 -1.06 9.556 9.556 0 0 0 -13.517 0 0.75 0.75 0 1 0 1.061 1.06 8.056 8.056 0 0 1 2.614 -1.747Z" +
        "M7 5.61a5.526 5.526 0 0 0 -3.919 1.63 0.75 0.75 0 0 1 -1.064 -1.058 7.027 7.027 0 0 1 9.966 0 0.75 0.75 0 1 1 -1.064 1.058A5.526 5.526 0 0 0 7 5.61Z" +
        "m-0.98 2.939a2.594 2.594 0 0 1 2.867 0.58 0.75 0.75 0 1 0 1.075 -1.047 4.094 4.094 0 0 0 -5.866 0A0.75 0.75 0 1 0 5.17 9.13c0.242 -0.248 0.531 -0.446 0.85 -0.58Z" +
        "m-0.612 3.164a1.592 1.592 0 1 1 3.184 0 1.592 1.592 0 0 1 -3.184 0Z",
    "S;M12 20h.01|S;M2 8.82a15 15 0 0 1 20 0|S;M5 12.859a10 10 0 0 1 14 0|S;M8.5 16.429a5 5 0 0 1 7 0",
)

/** A closed padlock, for what a password or the screen lock keeps shut. */
val LockGlyph = GlimGlyphData(
    "Lock", "-0.399 -0.797 14.797 14.797",
    "F;M3 5.6V3.2a4 4 0 0 1 8 0V5.6H9V3.2a2 2 0 0 0-4 0V5.6Z|" +
        "E;M3 5.6h8a1.5 1.5 0 0 1 1.5 1.5v5.4a1.5 1.5 0 0 1-1.5 1.5h-8a1.5 1.5 0 0 1-1.5-1.5v-5.4a1.5 1.5 0 0 1 1.5-1.5ZM7 8.35a1.25 1.25 0 1 0 0 2.5a1.25 1.25 0 1 0 0-2.5Z",
    "S;M5 11H19A2 2 0 0 1 21 13V20A2 2 0 0 1 19 22H5A2 2 0 0 1 3 20V13A2 2 0 0 1 5 11Z|S;M7 11V7a5 5 0 0 1 10 0v4",
)
