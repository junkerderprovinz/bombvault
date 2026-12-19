package bombvault.halleluja.design.ui

import androidx.compose.runtime.setValue
import androidx.compose.runtime.getValue
import androidx.compose.animation.animateColorAsState
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.tween
import androidx.compose.foundation.ExperimentalFoundationApi
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.combinedClickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.interaction.collectIsPressedAsState
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.foundation.selection.selectableGroup
import androidx.compose.foundation.layout.navigationBars
import androidx.compose.foundation.layout.windowInsetsPadding
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.RowScope
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.wrapContentHeight
import androidx.compose.foundation.selection.selectable
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.compositeOver
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.text.style.TextAlign
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.github.junkerderprovinz.glimstone.GlimCard
import io.github.junkerderprovinz.glimstone.GlimGlyph
import io.github.junkerderprovinz.glimstone.GlimGlyphData
import io.github.junkerderprovinz.glimstone.GlimListRow
import io.github.junkerderprovinz.glimstone.GlimTheme
import io.github.junkerderprovinz.glimstone.accentInk
import io.github.junkerderprovinz.glimstone.glimOutline
import io.github.junkerderprovinz.glimstone.glimSurface
import io.github.junkerderprovinz.glimstone.nested
import io.github.junkerderprovinz.glimstone.statusFailWash
import io.github.junkerderprovinz.glimstone.statusOkWash
import io.github.junkerderprovinz.glimstone.statusWarnWash
import io.github.junkerderprovinz.glimstone.GlimTone

// Blocks without a GlimStone component. They read the theme tokens only.

/** The accent fill a chosen or pressed row takes: the accent over the card, never a line or a tick. */
@Composable
fun chosenFill(): Color = GlimTheme.colors.accent.copy(alpha = 0.24f)

/** A card with its name on a notch over the top edge. */
@Composable
fun NotchCard(title: String?, modifier: Modifier = Modifier, content: @Composable ColumnScope.() -> Unit) {
    val c = GlimTheme.colors
    Box(modifier.fillMaxWidth().padding(top = if (title != null) 11.dp else 0.dp)) {
        GlimCard(Modifier.fillMaxWidth(), padding = PaddingValues(start = 12.dp, end = 12.dp, top = if (title != null) 20.dp else 12.dp, bottom = 12.dp)) {
            Column(content = content)
        }
        if (title != null) {
            Text(
                title.uppercase(),
                Modifier
                    .offset(x = 12.dp, y = (-11).dp)
                    .glimSurface(c.accent, glimOutline(c.shape.pill))
                    .height(22.dp)
                    .padding(horizontal = 10.dp)
                    .wrapContentHeight(Alignment.CenterVertically),
                style = Txt.meta.copy(color = c.accentContrast, fontSize = 12.sp, letterSpacing = 0.05.sp),
            )
        }
    }
}

@Composable
fun Text(text: String, modifier: Modifier = Modifier, style: androidx.compose.ui.text.TextStyle = Txt.body, textAlign: TextAlign? = null, maxLines: Int = Int.MAX_VALUE) =
    androidx.compose.material3.Text(text, modifier, style = style, textAlign = textAlign, maxLines = maxLines, overflow = androidx.compose.ui.text.style.TextOverflow.Ellipsis)

/** The square a row starts with: a coloured initial for an app, or a glyph on the accent wash. */
@Composable
fun RowTile(modifier: Modifier = Modifier, fill: Color? = null, content: @Composable () -> Unit) {
    val c = GlimTheme.colors
    Box(
        modifier.size(40.dp).clip(glimOutline(c.shape.nested)).background(fill ?: c.accentSoft),
        contentAlignment = Alignment.Center,
    ) { content() }
}

@Composable
fun GlyphTile(glyph: GlimGlyphData, modifier: Modifier = Modifier) {
    RowTile(modifier) { GlimGlyph(glyph, size = 22.dp, color = GlimTheme.colors.accentInk) }
}

@OptIn(ExperimentalFoundationApi::class)
@Composable
fun ListRow(
    title: String,
    modifier: Modifier = Modifier,
    sub: String? = null,
    leading: (@Composable () -> Unit)? = null,
    trailing: (@Composable RowScope.() -> Unit)? = null,
    onClick: (() -> Unit)? = null,
    onLongClick: (() -> Unit)? = null,
    selected: Boolean = false,
    dim: Boolean = false,
    minHeight: Dp = 56.dp,
    glyph: GlimGlyphData? = null,
) {
    if (glyph != null && onClick == null && onLongClick == null && !selected && !dim) {
        GlimListRow(title, modifier, glyph, sub, end = trailing)
        return
    }
    val leading = leading ?: glyph?.let { g -> { GlyphTile(g) } }
    val c = GlimTheme.colors
    val motion = GlimTheme.motion
    val ground by animateColorAsState(if (selected) chosenFill() else Color.Transparent, tween(motion.controlDur, easing = motion.ease), label = "row")
    val act = if (onClick != null || onLongClick != null) {
        Modifier.combinedClickable(onClick = { onClick?.invoke() }, onLongClick = onLongClick, role = if (onLongClick != null) null else Role.Button)
    } else Modifier
    Row(
        modifier.fillMaxWidth().heightIn(min = minHeight).clip(glimOutline(c.shape.control)).background(ground).then(act).padding(8.dp),
        horizontalArrangement = Arrangement.spacedBy(12.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        if (leading != null) Box(Modifier.alpha(if (dim) 0.55f else 1f)) { leading() }
        Column(Modifier.weight(1f)) {
            Text(title, style = Txt.name.copy(color = c.stoneText.copy(alpha = if (dim) 0.55f else 1f)))
            if (sub != null) Text(sub, style = Txt.sub)
        }
        if (trailing != null) trailing()
    }
}

/** One of a few rows of which a single is chosen. The chosen one takes the accent fill. */
@Composable
fun PickRow(
    selected: Boolean,
    title: String,
    onClick: (() -> Unit)?,
    modifier: Modifier = Modifier,
    sub: String? = null,
    leading: (@Composable () -> Unit)? = null,
    trailing: (@Composable RowScope.() -> Unit)? = null,
    role: Role = Role.RadioButton,
) {
    val c = GlimTheme.colors
    val motion = GlimTheme.motion
    val ground by animateColorAsState(if (selected) chosenFill().compositeOver(c.stoneSurface2) else c.stoneSurface2, tween(motion.controlDur, easing = motion.ease), label = "pick")
    Row(
        modifier
            .fillMaxWidth()
            .heightIn(min = 64.dp)
            .clip(glimOutline(c.shape.control))
            .background(ground)
            .selectable(selected, enabled = onClick != null, role = role, onClick = { onClick?.invoke() })
            .alpha(if (onClick == null) 0.45f else 1f)
            .padding(horizontal = 12.dp, vertical = 8.dp),
        horizontalArrangement = Arrangement.spacedBy(12.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        if (leading != null) leading()
        Column(Modifier.weight(1f)) {
            Text(title, style = Txt.name.copy(fontWeight = if (selected) GlimTypeStrong else GlimTypeMedium))
            if (sub != null) Text(sub, style = Txt.sub)
        }
        if (trailing != null) trailing()
    }
}

private val GlimTypeStrong = io.github.junkerderprovinz.glimstone.GlimType.strong
private val GlimTypeMedium = io.github.junkerderprovinz.glimstone.GlimType.medium

enum class Mood { Neutral, Ok, Fail, Warn }

@Composable
fun Badge(text: String, mood: Mood = Mood.Neutral, glyph: GlimGlyphData? = null, modifier: Modifier = Modifier) {
    val c = GlimTheme.colors
    val (bg, ink) = when (mood) {
        Mood.Ok -> c.statusOkWash to c.statusOkText
        Mood.Fail -> c.statusFailWash to c.statusFailText
        Mood.Warn -> c.statusWarnWash to c.statusWarnText
        Mood.Neutral -> c.statusNeutralBg to c.statusNeutralText
    }
    Row(
        modifier.height(22.dp).clip(glimOutline(c.shape.pill)).background(bg).padding(horizontal = 8.dp),
        horizontalArrangement = Arrangement.spacedBy(4.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        if (glyph != null) GlimGlyph(glyph, size = 13.dp, color = ink)
        Text(text, style = Txt.meta.copy(color = ink), maxLines = 1)
    }
}

/** The small status light: steady, or pulsing while something runs. */
@Composable
fun StatusDot(mood: Mood = Mood.Ok, live: Boolean = false, modifier: Modifier = Modifier) {
    val c = GlimTheme.colors
    val motion = GlimTheme.motion
    val colour = when (mood) {
        Mood.Ok -> c.statusOkSolid
        Mood.Fail -> c.statusFailSolid
        Mood.Warn -> c.statusWarnSolid
        Mood.Neutral -> c.toggleOff
    }
    var dim by remember { mutableStateOf(false) }
    val alpha by animateFloatAsState(if (live && dim) 0.4f else 1f, tween(if (live) motion.pulseDur / 2 else 0), label = "pulse")
    LaunchedEffect(live, motion.pulseDur) {
        while (live && motion.pulseDur > 0) {
            kotlinx.coroutines.delay((motion.pulseDur / 2).toLong())
            dim = !dim
        }
        dim = false
    }
    Box(modifier.size(8.dp).alpha(alpha).background(colour, CircleShape))
}

@Composable
fun Hero(modifier: Modifier = Modifier, content: @Composable ColumnScope.() -> Unit) {
    GlimCard(modifier.fillMaxWidth(), padding = PaddingValues(16.dp)) { Column(content = content) }
}

/** A filled call to action at 56dp, the size the screens use for their one main button. */
@Composable
fun BigButton(label: String, onClick: (() -> Unit)?, modifier: Modifier = Modifier, glyph: GlimGlyphData? = null, tone: GlimTone = GlimTone.Accent) {
    val c = GlimTheme.colors
    val motion = GlimTheme.motion
    val interaction = remember { MutableInteractionSource() }
    val (fill, ink) = when (tone) {
        GlimTone.Accent -> c.accent to c.accentContrast
        else -> c.stoneSurface3 to c.stoneText
    }
    val pressed by interaction.collectIsPressedAsState()
    val ground by animateColorAsState(if (pressed) fill.copy(alpha = 0.86f) else fill, tween(motion.controlDur, easing = motion.ease), label = "big")
    val scale by animateFloatAsState(if (pressed) 0.97f else 1f, tween(motion.controlDur, easing = motion.spring), label = "press")
    Row(
        modifier
            .fillMaxWidth()
            .graphicsLayer { scaleX = scale; scaleY = scale }
            .alpha(if (onClick == null) 0.38f else 1f)
            .height(56.dp)
            .clip(glimOutline(c.shape.control))
            .background(ground)
            .clickable(interaction, indication = null, enabled = onClick != null, role = Role.Button) { onClick?.invoke() }
            .padding(horizontal = 16.dp),
        horizontalArrangement = Arrangement.Center,
        verticalAlignment = Alignment.CenterVertically,
    ) {
        if (glyph != null) {
            GlimGlyph(glyph, size = 18.dp, color = ink)
            Spacer(Modifier.width(8.dp))
        }
        Text(label, style = Txt.title.copy(color = ink), maxLines = 1)
    }
}

/** A quieter 48dp button for the second choice on a screen. */
@Composable
fun QuietButton(label: String, onClick: (() -> Unit)?, modifier: Modifier = Modifier, glyph: GlimGlyphData? = null, accentText: Boolean = false, danger: Boolean = false, primary: Boolean = false) {
    val c = GlimTheme.colors
    val motion = GlimTheme.motion
    val interaction = remember { MutableInteractionSource() }
    val pressed by interaction.collectIsPressedAsState()
    val fill = when {
        primary -> c.accent
        danger -> c.statusFailWash
        accentText -> Color.Transparent
        else -> c.stoneSurface2
    }
    val ink = when {
        primary -> c.accentContrast
        danger -> c.statusFailText
        accentText -> c.accentInk
        else -> c.stoneText
    }
    val ground by animateColorAsState(if (pressed && !primary) c.stoneSurface3 else fill, tween(motion.controlDur, easing = motion.ease), label = "quiet")
    Row(
        modifier
            .alpha(if (onClick == null) 0.38f else 1f)
            .heightIn(min = 48.dp)
            .clip(glimOutline(c.shape.control))
            .background(ground)
            .clickable(interaction, indication = null, enabled = onClick != null, role = Role.Button) { onClick?.invoke() }
            .padding(horizontal = 16.dp),
        horizontalArrangement = Arrangement.Center,
        verticalAlignment = Alignment.CenterVertically,
    ) {
        if (glyph != null) {
            GlimGlyph(glyph, size = 18.dp, color = ink)
            Spacer(Modifier.width(8.dp))
        }
        Text(label, style = Txt.name.copy(color = ink), textAlign = TextAlign.Center)
    }
}


/** Content that opens and closes by height, for the settings a switch turns on. */
@Composable
fun Fold(open: Boolean, content: @Composable () -> Unit) {
    androidx.compose.animation.AnimatedVisibility(
        open,
        enter = androidx.compose.animation.expandVertically(tween(GlimTheme.motion.contentDur)),
        exit = androidx.compose.animation.shrinkVertically(tween(GlimTheme.motion.contentDur)),
    ) { Column { content() } }
}

/** One tile of a settings card: its glyph, name and subline, with a badge while something is still to do. */
@Composable
fun SettingsTile(title: String, sub: String, glyph: GlimGlyphData, onClick: () -> Unit, modifier: Modifier = Modifier, open: String? = null) {
    val c = GlimTheme.colors
    Column(
        modifier.clip(glimOutline(c.shape.control)).background(c.stoneSurface2).clickable(role = Role.Button, onClick = onClick).padding(12.dp),
        verticalArrangement = Arrangement.spacedBy(8.dp),
    ) {
        Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween, verticalAlignment = Alignment.Top) {
            GlyphTile(glyph)
            if (open != null) Badge(open, Mood.Warn)
        }
        Text(title, style = Txt.title)
        Text(sub, style = Txt.sub)
    }
}

/** Tiles in rows of two, each row as high as its taller tile. */
@Composable
fun TileGrid(tiles: List<@Composable (Modifier) -> Unit>) {
    Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
        tiles.chunked(2).forEach { row ->
            Row(Modifier.fillMaxWidth().height(androidx.compose.foundation.layout.IntrinsicSize.Max), horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                row.forEach { tile -> tile(Modifier.weight(1f).fillMaxHeight()) }
                if (row.size == 1) Spacer(Modifier.weight(1f))
            }
        }
    }
}

/** One place of [GlyphNav]. [label] is read out by TalkBack and never drawn. */
class NavTab(val id: String, val label: String, val glyph: GlimGlyphData, val count: Int = 0)

/** The bar of the main places: glyphs only, each centred, with the accent pill behind the chosen one. */
@Composable
fun GlyphNav(tabs: List<NavTab>, selected: String, onSelect: (String) -> Unit, modifier: Modifier = Modifier) {
    val c = GlimTheme.colors
    val motion = GlimTheme.motion
    Row(
        modifier.fillMaxWidth().background(c.stoneSurface).windowInsetsPadding(WindowInsets.navigationBars).height(64.dp).selectableGroup(),
    ) {
        tabs.forEach { tab ->
            val chosen = tab.id == selected
            val ground by animateColorAsState(if (chosen) c.accent else Color.Transparent, tween(motion.controlDur, easing = motion.ease), label = "nav")
            Box(
                Modifier.weight(1f).fillMaxHeight().selectable(chosen, role = Role.Tab) { onSelect(tab.id) }.semantics { contentDescription = tab.label },
                contentAlignment = Alignment.Center,
            ) {
                Box(Modifier.size(56.dp, 32.dp).clip(glimOutline(c.shape.pill)).background(ground), contentAlignment = Alignment.Center) {
                    GlimGlyph(tab.glyph, size = 24.dp, color = if (chosen) c.accentContrast else c.stoneTextSub)
                }
                if (tab.count > 0) Badge(tab.count.toString(), Mood.Warn, modifier = Modifier.align(Alignment.TopCenter).offset(x = 22.dp, y = 8.dp))
            }
        }
    }
}
