package bombvault.halleluja.design.ui

import androidx.compose.foundation.clickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.res.stringResource
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.clearAndSetSemantics
import androidx.compose.ui.unit.dp
import bombvault.halleluja.design.R
import bombvault.halleluja.design.model.BackupUi
import bombvault.halleluja.design.model.Hero
import bombvault.halleluja.design.model.TileState
import bombvault.halleluja.design.model.percent
import io.github.junkerderprovinz.glimstone.GlimGlyph
import io.github.junkerderprovinz.glimstone.GlimGlyphData
import io.github.junkerderprovinz.glimstone.GlimGlyphs
import io.github.junkerderprovinz.glimstone.GlimMetrics
import io.github.junkerderprovinz.glimstone.GlimText
import io.github.junkerderprovinz.glimstone.GlimTextStep
import io.github.junkerderprovinz.glimstone.GlimTheme
import io.github.junkerderprovinz.glimstone.GlimType
import io.github.junkerderprovinz.glimstone.glimOutline
import io.github.junkerderprovinz.glimstone.glimSurface

private const val JUST_NOW_S = 60

/** Shows the tile in a small picture of the quick settings, where it already works, and puts the real one there. */
@Composable
fun TileSheet(c: AppController, close: () -> Unit) {
    val state by c.tile.state.collectAsState()
    val backup by c.backup.state.collectAsState()
    BottomSheet(
        stringResource(R.string.ui_tile), close, stringResource(R.string.ui_tile_tip),
        actions = { leave ->
            Btn(stringResource(R.string.ui_close), GlimGlyphs.close, leave)
            if (state == TileState.Offer) Btn(stringResource(R.string.ui_tile_add), GlimGlyphs.add, c.tile::add, main = true)
        },
    ) {
        val colors = GlimTheme.colors
        Column(
            Modifier.fillMaxWidth().glimSurface(colors.stoneSurface2, glimOutline(colors.shape.card)).padding(GlimMetrics.space6),
            verticalArrangement = Arrangement.spacedBy(GlimMetrics.space4),
        ) {
            val gap = Arrangement.spacedBy(GlimMetrics.space4)
            val off = stringResource(R.string.ui_off)
            val other = Modifier.weight(1f).clearAndSetSemantics {}
            Row(horizontalArrangement = gap) {
                Pad(GlimGlyphs.network, stringResource(R.string.ui_tile_wifi), stringResource(R.string.ui_on), true, other)
                Pad(GlimGlyphs.moon, stringResource(R.string.ui_tile_dnd), off, false, other)
            }
            Row(horizontalArrangement = gap) {
                val running = backup.hero == Hero.Running
                Pad(
                    GlimGlyphs.backupNow, stringResource(R.string.ui_backup_now), tileText(backup), running,
                    Modifier.weight(1f).clickable(remember { MutableInteractionSource() }, indication = null, enabled = !running, role = Role.Button, onClick = c::backupNow),
                )
                Pad(GlimGlyphs.flash, stringResource(R.string.ui_tile_torch), off, false, other)
            }
        }
        when (state) {
            TileState.Added -> Row(Modifier.align(Alignment.End)) { OkBadge(stringResource(R.string.ui_tile_there)) }
            TileState.ByHand -> GlimText(stringResource(R.string.ui_tile_hand), step = GlimTextStep.Subline, color = colors.stoneTextSub)
            TileState.Offer -> Unit
        }
    }
}

@Composable
private fun tileText(ui: BackupUi): String = when {
    ui.run.running -> stringResource(R.string.tile_running, ui.run.percent())
    ui.hero == Hero.Running -> stringResource(R.string.ui_job_running)
    ui.lastBackup == 0L -> stringResource(R.string.tile_never)
    System.currentTimeMillis() / 1000 - ui.lastBackup < JUST_NOW_S -> stringResource(R.string.tile_just_now)
    else -> whenText(ui.lastBackup)
}

@Composable
private fun Pad(glyph: GlimGlyphData, name: String, state: String, on: Boolean, modifier: Modifier) {
    val c = GlimTheme.colors
    val ink = if (on) c.accentContrast else c.stoneText
    Row(
        Modifier.glimSurface(if (on) c.accent else c.stoneSurface3, glimOutline(c.shape.card)).then(modifier).heightIn(min = 56.dp).padding(horizontal = GlimMetrics.space6, vertical = GlimMetrics.space4),
        horizontalArrangement = Arrangement.spacedBy(GlimMetrics.space4),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        GlimGlyph(glyph, size = 20.dp, color = ink)
        Column(Modifier.weight(1f)) {
            GlimText(name, step = GlimTextStep.Subline, weight = GlimType.strong, color = ink, maxLines = 1)
            GlimText(state, step = GlimTextStep.Meta, color = ink, maxLines = 1)
        }
    }
}
