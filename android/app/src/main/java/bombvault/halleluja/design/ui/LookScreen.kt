package bombvault.halleluja.design.ui

import android.os.SystemClock
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.SolidColor
import androidx.compose.ui.graphics.toArgb
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.unit.dp
import bombvault.halleluja.design.R
import bombvault.halleluja.design.model.Density
import bombvault.halleluja.design.model.DiscoFinder
import bombvault.halleluja.design.model.Look
import bombvault.halleluja.design.model.NoticeKind
import bombvault.halleluja.design.model.Theme
import bombvault.halleluja.design.title
import io.github.junkerderprovinz.glimstone.GlimGlyph
import io.github.junkerderprovinz.glimstone.GlimGlyphStyle
import io.github.junkerderprovinz.glimstone.GlimGlyphs
import io.github.junkerderprovinz.glimstone.GlimLabelMode
import io.github.junkerderprovinz.glimstone.GlimLayout
import io.github.junkerderprovinz.glimstone.GlimLight
import io.github.junkerderprovinz.glimstone.GlimMetrics
import io.github.junkerderprovinz.glimstone.GlimMotion
import io.github.junkerderprovinz.glimstone.GlimShape
import io.github.junkerderprovinz.glimstone.GlimTheme
import io.github.junkerderprovinz.glimstone.GlimToneStrength
import io.github.junkerderprovinz.glimstone.isLight

@Composable
fun LookPage(c: AppController, host: HostState) = SubPage(c, stringResource(R.string.ui_set_look)) {
    Card(stringResource(R.string.ui_look_display)) { DisplayRows(c, host) }
    if (c.phoneMode) Card(stringResource(R.string.ui_look_notices)) { NoticeRows(c, host) }
    Card(stringResource(R.string.ui_look_labels), stringResource(R.string.ui_look_labels_tip)) {
        val modes = listOf(
            Choice(GlimLabelMode.Text, stringResource(R.string.ui_label_text), GlimGlyphs.labelText),
            Choice(GlimLabelMode.TextGlyph, stringResource(R.string.ui_label_both), GlimGlyphs.labelTextGlyph),
            Choice(GlimLabelMode.Glyph, stringResource(R.string.ui_label_glyph), GlimGlyphs.labelGlyph),
        )
        val buttons = stringResource(R.string.ui_look_buttons)
        FormRow(buttons, wide = true) { GlyphStrip(buttons, modes, c.look.buttons, { m -> c.setLook { it.copy(buttons = m) } }) }
        val tabs = stringResource(R.string.ui_look_tabs)
        FormRow(tabs, wide = true) { GlyphStrip(tabs, modes, c.look.tabs, { m -> c.setLook { it.copy(tabs = m) } }) }
    }
    Card(stringResource(R.string.ui_look_colours)) { ColourRows(c) }
}

@Composable
private fun <T> PickRow(label: String, choices: List<Choice<T>>, value: T, tip: String? = null, onPick: (T) -> Unit) =
    FormRow(label, tip, wide = true) { Strip(label, choices, value, onPick) }

@Composable
private fun DisplayRows(c: AppController, host: HostState) {
    val look = c.look
    val off = stringResource(R.string.ui_off)
    PickRow(
        stringResource(R.string.ui_look_scheme),
        listOf(
            Choice(Theme.Dark, stringResource(R.string.ui_look_dark), GlimGlyphs.moon),
            Choice(Theme.Light, stringResource(R.string.ui_look_light), GlimGlyphs.sun),
            Choice(Theme.System, stringResource(R.string.ui_look_system), GlimGlyphs.themeSystem),
        ),
        c.theme, onPick = c::setTheme,
    )
    SwitchRow(stringResource(R.string.ui_look_oled), host.oled, if (GlimTheme.colors.isLight) null else c.host::useOled, stringResource(R.string.ui_look_oled_sub))
    PickRow(
        stringResource(R.string.ui_look_tone),
        listOf(
            Choice(GlimToneStrength.Neutral, stringResource(R.string.ui_tone_neutral), GlimGlyphs.toneNeutral),
            Choice(GlimToneStrength.Soft, stringResource(R.string.ui_tone_soft), GlimGlyphs.toneSoft),
            Choice(GlimToneStrength.Strong, stringResource(R.string.ui_tone_strong), GlimGlyphs.toneStrong),
        ),
        look.toneStrength, stringResource(R.string.ui_look_tone_tip),
    ) { v -> c.setLook { it.copy(toneStrength = v) } }
    PickRow(
        stringResource(R.string.ui_look_corners),
        listOf(
            Choice(GlimShape.Round, stringResource(R.string.ui_corner_round), GlimGlyphs.cornerRound),
            Choice(GlimShape.Soft, stringResource(R.string.ui_corner_soft), GlimGlyphs.cornerSoft),
            Choice(GlimShape.Square, stringResource(R.string.ui_corner_square), GlimGlyphs.cornerSquare),
        ),
        look.shape, stringResource(R.string.ui_look_corners_tip),
    ) { v -> c.setLook { it.copy(shape = v) } }
    PickRow(
        stringResource(R.string.ui_look_motion),
        listOf(
            Choice(GlimMotion.Off, off, GlimGlyphs.motionOff),
            Choice(GlimMotion.Subtle, stringResource(R.string.ui_motion_subtle), GlimGlyphs.motionSubtle),
            Choice(GlimMotion.Wild, stringResource(R.string.ui_motion_wild), GlimGlyphs.motionWild),
        ),
        look.motion, stringResource(R.string.ui_look_motion_tip),
    ) { v -> c.setLook { it.copy(motion = v) } }
    PickRow(
        stringResource(R.string.ui_look_lighting),
        listOf(
            Choice(GlimLight.Off, off, GlimGlyphs.lightOff),
            Choice(GlimLight.Edge, stringResource(R.string.ui_light_edge), GlimGlyphs.lightEdge),
            Choice(GlimLight.Glow, stringResource(R.string.ui_light_glow), GlimGlyphs.lightGlow),
        ),
        look.light, stringResource(R.string.ui_look_lighting_tip),
    ) { v -> c.setLook { it.copy(light = v) } }
    PickRow(
        stringResource(R.string.ui_look_glyphs),
        listOf(
            Choice(GlimGlyphStyle.Filled, stringResource(R.string.ui_glyph_filled), GlimGlyphs.glyphsFilled),
            Choice(GlimGlyphStyle.Line, stringResource(R.string.ui_glyph_line), GlimGlyphs.glyphsLine),
        ),
        look.glyphs, stringResource(R.string.ui_look_glyphs_tip),
    ) { v -> c.setLook { it.copy(glyphs = v) } }
    PickRow(
        stringResource(R.string.ui_look_layout),
        listOf(
            Choice(GlimLayout.Cards, stringResource(R.string.ui_layout_cards), GlimGlyphs.layoutCards),
            Choice(GlimLayout.Flat, stringResource(R.string.ui_layout_flat), GlimGlyphs.layoutFlat),
        ),
        look.layout, stringResource(R.string.ui_look_layout_tip),
    ) { v -> c.setLook { it.copy(layout = v) } }
    PickRow(
        stringResource(R.string.ui_look_density),
        listOf(
            Choice(Density.Compact, stringResource(R.string.ui_density_compact), GlimGlyphs.grip),
            Choice(Density.Normal, stringResource(R.string.ui_density_normal), GlimGlyphs.dashboard),
            Choice(Density.Airy, stringResource(R.string.ui_density_airy), GlimGlyphs.move),
        ),
        look.density, stringResource(R.string.ui_look_density_tip),
    ) { v -> c.setLook { it.copy(density = v) } }
    FormRow(stringResource(R.string.ui_look_hidden), stringResource(R.string.ui_look_hidden_tip)) {
        Btn(stringResource(R.string.ui_show_again), GlimGlyphs.eye, if (c.dismissed.isEmpty()) null else c::showHints)
    }
    if (!c.phoneMode) QuietRow(c, host)
}

@Composable
private fun NoticeRows(c: AppController, host: HostState) {
    NoticeKind.entries.forEach { kind ->
        val tip = when (kind) {
            NoticeKind.Failed -> null
            NoticeKind.Overdue -> stringResource(R.string.ui_notice_overdue_tip)
            NoticeKind.Comeback -> stringResource(R.string.ui_notice_comeback_tip)
        }
        SwitchRow(stringResource(kind.title), kind in host.notices, { c.host.useNotice(kind, it) }, tip)
    }
    QuietRow(c, host)
}

@Composable
private fun QuietRow(c: AppController, host: HostState) =
    SwitchRow(stringResource(R.string.ui_look_quiet), host.quiet, c.host::useQuiet, stringResource(R.string.ui_look_quiet_tip))

@Composable
private fun ColumnScope.ColourRows(c: AppController) {
    val look = c.look
    val names = listOf(
        R.string.ui_colour_yellow, R.string.ui_colour_blue, R.string.ui_colour_green, R.string.ui_colour_red,
        R.string.ui_colour_purple, R.string.ui_colour_orange, R.string.ui_colour_teal, R.string.ui_colour_magenta,
    ).map { stringResource(it) }
    val own = stringResource(R.string.ui_colour_own)
    val wheel = Brush.sweepGradient((look.palette + look.palette.first()).map(::colourOf))
    val accent = "#%06X".format(accentOf(look).toArgb() and 0xFFFFFF)
    DiscRow(stringResource(R.string.ui_look_accent)) {
        Look.ACCENTS.forEachIndexed { i, hex -> Disc(names[i], look.accent == hex, SolidColor(colourOf(hex)), { c.setLook { it.copy(accent = hex) } }) }
        if (systemAccent) {
            Disc(stringResource(R.string.ui_look_system), look.accent.isEmpty(), SolidColor(GlimTheme.colors.stoneSurface3), { c.setLook { it.copy(accent = "") } }) {
                GlimGlyph(GlimGlyphs.accentSystem, size = 14.dp)
            }
        }
        val mixed = look.accent.isNotEmpty() && look.accent !in Look.ACCENTS
        PickerDisc(own, mixed, if (mixed) SolidColor(colourOf(look.accent)) else wheel, accent) { hex -> c.setLook { it.copy(accent = hex) } }
    }
    DiscRow(stringResource(R.string.ui_look_tone)) {
        val ring = Brush.radialGradient(0.52f to Color.Transparent, 0.56f to GlimTheme.colors.accent)
        Disc(stringResource(R.string.ui_tone_follow), look.tone.isEmpty(), ring, { c.setLook { it.copy(tone = "") } })
        Look.ACCENTS.forEachIndexed { i, hex -> Disc(names[i], look.tone == hex, SolidColor(colourOf(hex)), { c.setLook { it.copy(tone = hex) } }) }
        val mixed = look.tone.isNotEmpty() && look.tone !in Look.ACCENTS
        PickerDisc(own, mixed, if (mixed) SolidColor(colourOf(look.tone)) else wheel, look.tone.ifEmpty { accent }) { hex -> c.setLook { it.copy(tone = hex) } }
    }
    val finder = remember { DiscoFinder() }
    var found by remember { mutableStateOf(look.disco) }
    Hued {
        SwitchRow(
            stringResource(R.string.ui_look_rainbow), look.rainbow,
            { on ->
                if (on && finder.switchedOn(SystemClock.elapsedRealtime())) found = true
                c.setLook { it.copy(rainbow = on) }
            },
            stringResource(R.string.ui_look_rainbow_tip),
        )
    }
    Reveal(look.rainbow) {
        Column(verticalArrangement = Arrangement.spacedBy(GlimMetrics.space2)) {
            if (found) {
                Hued { SwitchRow(stringResource(R.string.ui_look_disco), look.disco, { on -> c.setLook { it.copy(disco = on) } }, stringResource(R.string.ui_look_disco_tip)) }
            }
            Hued { SwitchRow(stringResource(R.string.ui_look_reactive), look.reactive, { on -> c.setLook { it.copy(reactive = on) } }, stringResource(R.string.ui_look_reactive_tip)) }
            Hued { SwitchRow(stringResource(R.string.ui_look_rotate), look.rotate, { on -> c.setLook { it.copy(rotate = on) } }, stringResource(R.string.ui_look_rotate_tip)) }
            PaletteRow(c, look)
        }
    }
}

@Composable
private fun PaletteRow(c: AppController, look: Look) = DiscRow(stringResource(R.string.ui_look_palette)) {
    look.palette.forEachIndexed { i, hex ->
        PickerDisc(stringResource(R.string.ui_palette_colour, i + 1), false, SolidColor(colourOf(hex)), hex) { picked ->
            c.setLook { it.copy(palette = it.palette.toMutableList().apply { set(i, picked) }) }
        }
    }
    val reset = { c.setLook { it.copy(palette = Look.PALETTE) } }
    Disc(stringResource(R.string.ui_palette_reset), false, SolidColor(GlimTheme.colors.stoneSurface2), if (look.palette == Look.PALETTE) null else reset) {
        GlimGlyph(GlimGlyphs.resetArrow, size = 16.dp)
    }
}
